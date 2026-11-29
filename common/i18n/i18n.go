package i18n

var en_US map[string]string = map[string]string{
	"hello": "Hello",
}

var zh_CN map[string]string = map[string]string{
	"approval.tool":      "工具",
	"approval.arguments": "参数",

	"approval.request":                  "审批请求",
	"approval.request.title":            "需要您的审批",
	"approval.request.content":          "请回复以下关键词进行审批：",
	"approval.request.keywords.accept":  "回复 `同意` 或 `Y` 或 `OK` → **批准执行** ✓",
	"approval.request.keywords.reject":  "回复 `拒绝` 或 `N` 或 `NO` → **拒绝执行** ✘",
	"approval.request.keywords.timeout": "审批将在 **5分钟** 后超时自动拒绝",

	"approval.response":         "审批响应",
	"approval.response.accept":  "审批成功",
	"approval.response.reject":  "审批拒绝",
	"approval.response.timeout": "审批超时",
}

var _lang = zh_CN
var _langMap = map[string]map[string]string{
	"en_US": en_US,
	"zh_CN": zh_CN,
}

func SetLang(lang string) {
	_lang = _langMap[lang]
}

func GetMessage(id string) string {
	if _, ok := _lang[id]; ok {
		return _lang[id]
	}
	return id
}
