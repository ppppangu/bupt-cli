package navigation

// Tutorial topics are shared by the offline CLI help and the TUI.
type Lesson struct {
	ID, Title, Text string
}

var Lessons = []Lesson{
	{"start", "首次使用", "在「5 账户管理」或首次引导中选「首次设置这台电脑」，启动本机工作区后登录学校账号。校外认证过期时先扫 WebVPN 二维码，再按提示完成统一身份认证。\n\n顶部常驻 5 个业务区，任意非输入页按数字键直达：\n  1 大模型 API · 2 算力服务器 · 3 存储资源 · 4 账单 · 5 账户管理\n按 Ctrl+K 可模糊搜索并直达任意服务器、任务、模型或功能。\n\n终端命令 bupt init 和 bupt login 也可完成首次设置。"},
	{"keys", "快捷键说明", "全局导航：任意非输入页按 1–5 切换五大板块（1 大模型 API · 2 算力服务器 · 3 存储资源 · 4 账单 · 5 账户管理），Ctrl+K 打开全局搜索，[ / ] 或鼠标点击切换页内子视图，? 查看当前页帮助。\n\n列表与表单：↑↓ 或 j/k 选择，Enter 执行，Tab / Shift+Tab 换控件，F2 触发当前表单主操作。/ 本页筛选，退格仅清除筛选不会误退页，Esc 返回上一级或取消输入，r 刷新。服务器和密钥列表按 n 新建，授权模型用 Space 勾选。服务器详情支持单键：s 连 SSH、f 端口转发、u 传文件、t 提任务、x 停机释放、l 看记录、b 看费用。\n\n编辑器与对话：普通多行编辑器中 Enter 换行、Ctrl+S 保存、F2 / Ctrl+Enter 保存并提交、Esc 取消修改。对话工作台底部直接打字，Enter 流式发送、Ctrl+J 或 Alt+Enter 换行、Esc 切到快捷栏（m 换模型、k 换 Key、g 看接入代码、t 切向量/重排、c 新对话、y 复制）。\n\n退出：q 退出（存在未提交表单或进行中请求时会二次确认），Ctrl+C 中断前台等待。"},
	{"api", "大模型 API 指南", "在「1 大模型 API」按 d 进入「对话与调试」，默认直接打开首个可用对话模型进入多轮流式对话台：按 Esc 后按 k 选择或新建调用密钥，回到输入框直接打字按 Enter 即可流式发送，按 t 可切到文本向量、语义相似度或重排序任务。\n\n按 g 进入「接入代码」，一键查看 Base URL、Python / curl 示例与导出 API Key 的环境变量命令。\n\n在「4 账单」可查看积分余额、调用次数与按日期/按模型明细。命令行可用 bupt api usage --days 7 查询。"},
	{"compute", "开卡与运行任务", "按 2 进入「算力服务器」，顶部子视图栏可按 [ / ] 切换：我的服务器 · 后台任务 · 机型与报价 · 配额与配置。\n\n按 n 新建服务器：选机型，填名称、运行上限和到期自动处理（默认停止并释放算力），按 F2 核对日价后提交。就绪后在服务器详情直接按 s 连 SSH、f 转发端口、u 上传文件、t 提交后台任务。\n\n计费规则：分配到 GPU/CPU/内存后即开始计费，仅停机（stop）仍继续计费，释放算力（release）后停止计算计费并将磁盘保留在回收站；块存储按天出详单但不扣点。"},
	{"cli", "CLI 入门", "bupt 打印命令索引。bupt help api 和 bupt help compute 列出业务命令。用 bupt help api model invoke --all 查看完整选项。\n\n脚本可用 --json 取得结构化结果，--output id 逐行输出 ID，bupt help --agent 获取带计费与副作用标签的精简命令目录。"},
	{"trouble", "常见问题", "会话过期时运行 bupt login 重新认证；用 bupt auth status 查看当前状态。\n\n模型调用找不到 Key 时，确认该 Key 已启用、已勾选目标模型且由当前控制器保管完整值。服务器与后台任务状态可用 bupt status 查看。"},
}
