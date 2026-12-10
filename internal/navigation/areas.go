// Package navigation defines the sections shared by the command index and the TUI.
package navigation

type Area struct {
	ID, Name, Summary string
	Commands          []string
}

const (
	APITitle     = "大模型 API"
	ComputeTitle = "算力服务器"
	StorageTitle = "存储资源"
	BillingTitle = "账单"
	AccountTitle = "账户管理"
	HelpTitle    = "帮助与反馈"
)

var Areas = []Area{
	{"api", APITitle, "模型目录、在线对话调试、API Key 与接入代码", []string{"api"}},
	{"compute", ComputeTitle, "管理 GPU/CPU 服务器、后台任务、机型报价与配额", []string{"compute", "compute instance", "ssh", "exec", "forward"}},
	{"resources", "机型与配额", "查看机型报价、算力配额和常用配置", []string{"compute catalog", "compute quota", "compute preset"}},
	{"work", "后台任务与记录", "提交后台任务、看日志、查看审批与执行记录", []string{"compute job", "compute scheduler", "compute task", "compute audit"}},
	{"files", StorageTitle, "浏览持久存储网盘、服务器传文件与公共数据集", []string{"compute storage", "cp", "sftp"}},
	{"access", AccountTitle, "校园账号登录、项目、公告协议与界面控制器设置", []string{"login", "logout", "account", "news", "agreement", "auth", "agent", "profile", "client key", "ssh-config", "init", "config", "client", "proxy", "doctor"}},
}

func Find(id string) (Area, bool) {
	for _, area := range Areas {
		if area.ID == id {
			return area, true
		}
	}
	return Area{}, false
}
