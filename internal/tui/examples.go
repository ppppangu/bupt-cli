package tui

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/shellquote"
)

type exampleChoice struct{ id, label string }

var snippetFormats = []exampleChoice{
	{"curl", "curl"}, {"python", "Python 标准库"}, {"json", "请求 JSON"}, {"bupt", "bupt 命令"},
}

func (w *workspace) copySnippet(text string) {
	w.screen.SetClipboard([]byte(text))
	w.notice = "已向终端发送复制请求，也可按 s 保存为文件。"
}

func (w *workspace) saveSnippet(text string) {
	w.edit("保存到新文件", "", func(path string) error {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("请填写新文件路径")
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, writeErr := f.WriteString(text)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			_ = os.Remove(path)
			if writeErr != nil {
				return writeErr
			}
			return closeErr
		}
		w.notice = "已保存 " + path
		return nil
	})
}
func (w *workspace) snippetPage(title, cmd, body string) {
	w.guidedSnippet(title, cmd, body, "")
}
func (w *workspace) guidedSnippet(title, cmd, body, hint string, next ...row) {
	w.push(&page{title: title, command: cmd, copyText: body, build: func() content {
		v := w.textContent(body)
		if hint != "" {
			v.facts = []string{hint}
		}
		copy := link("copy", "复制全文", "", cmd, func() { w.copySnippet(body) })
		copy.verb = "复制全文"
		save := link("save", "另存为新文件", "", "", func() { w.saveSnippet(body) })
		save.verb = "选择路径"
		v.rows = append(v.rows, copy, save)
		v.rows = append(v.rows, next...)
		return v
	}})
}

// Only the playground can submit a draft. Switching models here retains edits
// for this visit, including across a catalogue refresh.
type exampleBrowser struct {
	model  string
	format exampleChoice
	drafts map[string]*trialForm
}

func (w *workspace) readTrialPage(ctx context.Context, section string) (domain.PortalPage, error) {
	var result domain.PortalPage
	fresh := ctx.Value(manualRefresh{}) == true && !w.Cached
	err := w.Backend.Call(ctx, "portal.read", map[string]any{"section": section, "cached": w.Cached, "refresh": fresh}, &result)
	return result, err
}

func (w *workspace) integrationExamples(seed *trialForm) {
	browser := &exampleBrowser{format: snippetFormats[0], drafts: make(map[string]*trialForm)}
	if seed != nil {
		browser.model = seed.model.ID
		browser.drafts[browser.model] = seed
	}
	p := &page{title: "接入代码", bench: "code", command: "bupt api guide", queryMethod: "portal.read"}
	p.acceptDraft = func(d *trialForm) { browser.model = d.model.ID; browser.drafts[browser.model] = d }
	owner := w.bar.snapshot.CampusID
	p.onLeave = func() {
		if f := browser.drafts[browser.model]; f != nil && owner == w.bar.snapshot.CampusID {
			saved := w.trialDrafts[w.draftSlot(f)]
			w.rememberTrial(f, saved.outcome, saved.turns...)
		}
	}
	var config bool
	p.load = w.integrationExamplesLoader(p, browser, &config, nil)
	w.push(p)
}

func (w *workspace) integrationExamplesLoader(p *page, browser *exampleBrowser, config *bool, wrap func(content) content) func(context.Context) (func() content, error) {
	return func(ctx context.Context) (func() content, error) {
		guide, ge := w.readTrialPage(ctx, "guide")
		catalog, ce := w.readTrialPage(ctx, "model")
		base, _ := guide.Data["base_url"].(string)
		if len(catalog.Models) > 0 {
			w.cachedModels = slices.Clone(catalog.Models)
		}
		models := supportedModels(catalog.Models, "")
		return func() content {
			v := content{}
			p.copyText = ""
			if ge != nil {
				v.facts = append(v.facts, whenError(ge))
			}
			if ce != nil {
				v.facts = append(v.facts, whenError(ce))
			}
			v.rows = append(v.rows, sectionHeader("code-base", "接入地址与 Header"))
			if base != "" {
				v.rows = append(v.rows, primaryLink("base", "复制 Base URL", base, "bupt api guide", func() { w.copySnippet(base) }))
			} else {
				v.rows = append(v.rows, info("Base URL", "待学校提供，可在环境变量 BUPT_BASE_URL 中设置"))
			}
			var f *trialForm
			if len(models) > 0 {
				f = browser.draft(models)
			} else if ce != nil {
				f = browser.drafts[browser.model]
			}
			if f == nil || (browser.format.id != "json" && browser.format.id != "bupt") {
				headerSnippet := "Authorization: Bearer ${BUPT_API_KEY}\nContent-Type: application/json"
				v.rows = append(v.rows, link("header", "复制认证 Header", "Authorization: Bearer $BUPT_API_KEY · Content-Type: application/json", "", func() {
					w.copySnippet(headerSnippet)
				}))
			}
			v.rows = append(v.rows, sectionHeader("code-config", "示例代码配置"))
			if len(models) > 0 {
				v.rows = append(v.rows, link("model", "模型", browser.model, "bupt api model", func() {
					w.modelPicker(models, browser.model, func(m domain.PortalModel) {
						if f != nil && browser.drafts[m.ID] == nil {
							t, _ := domain.TrialFor(m)
							if t.Kind == f.template.Kind {
								copy := f.clone()
								copy.model, copy.template = m, t
								if !slices.Contains(copy.keyModels, m.ID) {
									copy.key, copy.keyName, copy.external = "", "", false
								}
								browser.drafts[m.ID] = copy
							}
						}
						browser.model = m.ID
					})
				}))
			}
			if f == nil {
				v.facts = append(v.facts, "请选择目录中支持调用示例的模型。")
			} else {
				f.models = models
				if f.similarity {
					v.facts = append(v.facts, "向量由网关返回，余弦相似度在本机计算。")
				}
				format := browser.format
				v.rows = append(v.rows, link("format", "示例格式", format.label, "", func() {
					w.chooseExample("选择示例格式", snippetFormats, browser.format.id, func(c exampleChoice) {
						browser.format = c
					})
				}))
				if format.id != "json" {
					keyLabel := "未选（代码中使用 $BUPT_API_KEY 占位）"
					if f.key != "" {
						name := cmp.Or(f.keyName, f.key)
						if format.id == "bupt" {
							keyLabel = name + " · 已填入下方 --key"
						} else {
							keyLabel = name + " · 已写入下方 export 命令"
						}
					} else if f.external && format.id != "bupt" {
						keyLabel = "环境变量 BUPT_API_KEY"
					}
					v.rows = append(v.rows,
						link("setup", "调用密钥", keyLabel, "bupt api key", func() { w.selectTrialKey(p, f, nil, format.id != "bupt") }),
					)
				}
				w.trialInputRows(&v, f, nil)
				w.trialLimitRow(&v, f)
				cmd := cmdline(f.args(false, "--format", format.id)...)
				generate := f.model.ExampleCode
				if f.similarity {
					generate = f.model.SimilarityExample
				}
				body, err := generate(f.input, format.id, base)
				if err == nil {
					body = embedExampleAuth(w.Config.Selected, format.id, body, f)
				}
				v.panelTitle = "接入代码 · " + format.label
				v.rows = append(v.rows, sectionHeader("code-export", "复制与导出"))
				if err != nil {
					v.panel = []string{"补全输入即可预览此格式的代码。"}
				} else {
					p.copyText = body
					v.panel = strings.Split(body, "\n")
					v.rows = append(v.rows,
						link("copy", "复制代码", "快捷键 c · 复制完整代码", cmd, func() { w.copySnippet(body) }),
					)
					if format.id != "json" {
						envCmd := exampleEnvSnippet(w.Config.Selected, base, format.id, f)
						v.rows = append(v.rows,
							link("copy-env", "复制环境变量命令", "export BUPT_BASE_URL / BUPT_API_KEY", "", func() { w.copySnippet(envCmd) }),
						)
					}
					v.rows = append(v.rows,
						link("save", "另存代码", "快捷键 s · 写入新文件", cmd, func() { w.saveSnippet(body) }),
					)
				}
			}
			if wrap != nil {
				v = wrap(v)
			}
			return v
		}, firstAccessError(ge, ce)
	}
}

func (b *exampleBrowser) draft(models []domain.PortalModel) *trialForm {
	at := slices.IndexFunc(models, func(m domain.PortalModel) bool { return m.ID == b.model })
	if at < 0 && b.model != "" {
		return nil
	}
	if at < 0 {
		at = max(0, slices.IndexFunc(models, func(m domain.PortalModel) bool { t, _ := domain.TrialFor(m); return t.Kind == "chat" }))
	}
	m := models[at]
	b.model = m.ID
	t, _ := domain.TrialFor(m)
	f := b.drafts[m.ID]
	if f == nil || f.template.Kind != t.Kind {
		f = &trialForm{template: t, input: copyTrial(t.Sample)}
		b.drafts[m.ID] = f
	}
	f.model = m
	f.template = t
	return f
}

func (w *workspace) chooseExample(title string, choices []exampleChoice, selected string, selectChoice func(exampleChoice)) {
	rowKey := func(id string) string {
		if id == "" {
			return "__all__"
		}
		return id
	}
	w.picker(title, func() content {
		v := content{}
		for _, c := range choices {
			choice := c
			detail := ""
			if choice.id == selected {
				detail = "已选"
			}
			v.rows = append(v.rows, link(rowKey(choice.id), choice.label, detail, "", func() { w.back(); selectChoice(choice) }))
		}
		return v
	})
	w.move(slices.IndexFunc(choices, func(c exampleChoice) bool { return c.id == selected }))
}

func embedExampleAuth(profile, formatID, body string, f *trialForm) string {
	switch formatID {
	case "curl":
		if f.key != "" {
			name := cmp.Or(f.keyName, f.key)
			return "# 1. 导出所选密钥「" + name + "」到环境变量（不写死明文）\n" +
				"export BUPT_API_KEY=\"$(bupt api key export --file - -- " + shellquote.Literal(f.key) + ")\"\n\n" +
				"# 2. 发起请求（已包含 Authorization 与 Content-Type 请求头）\n" + body
		}
		return "# 1. 设置环境变量（替换为你的完整 API Key）\n" +
			"export BUPT_API_KEY=\"sk-your-api-key\"\n\n" +
			"# 2. 发起请求（已包含 Authorization 与 Content-Type 请求头）\n" + body
	case "python":
		if f.key != "" {
			name := cmp.Or(f.keyName, f.key)
			return "# 先在终端执行以导出密钥「" + name + "」：\n" +
				"#   export BUPT_API_KEY=\"$(bupt api key export --file - -- " + shellquote.Literal(f.key) + ")\"\n\n" + body
		}
		return "# 先在终端设置环境变量：\n" +
			"#   export BUPT_API_KEY=\"sk-your-api-key\"\n\n" + body
	case "bupt":
		if f.key != "" {
			return strings.Replace(body, `--key "${BUPT_KEY_ID:?请设置选中模型的 Key ID}"`, "--key "+shellquote.Arg(f.key), 1)
		}
		return body
	default:
		return body
	}
}

func exampleEnvSnippet(profile, base, formatID string, f *trialForm) string {
	var lines []string
	if base != "" && formatID != "bupt" {
		lines = append(lines, "export BUPT_BASE_URL="+shellquote.Literal(base))
	}
	if f.key != "" {
		lines = append(lines, keySetup(profile, formatID != "bupt", f.key))
	} else if formatID == "bupt" {
		lines = append(lines, "export BUPT_PROFILE="+shellquote.Literal(profile), "export BUPT_KEY_ID=\"你的Key_ID\"")
	} else {
		lines = append(lines, "export BUPT_API_KEY=\"sk-your-api-key\"")
	}
	return strings.Join(lines, "\n")
}

func keySetup(profile string, exportKey bool, id string) string {
	text := "export BUPT_PROFILE=" + shellquote.Literal(profile) + "\nexport BUPT_KEY_ID=" + shellquote.Literal(id)
	if exportKey {
		text += `
BUPT_API_KEY=$(bupt api key export --file - -- "$BUPT_KEY_ID") && export BUPT_API_KEY`
	}
	return text
}
