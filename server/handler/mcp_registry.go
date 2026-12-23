package handler

import "github.com/gin-gonic/gin"

const (
	mcpServerName            = "stickynote-personal"
	mcpDefaultProtocol       = "2025-03-26"
	mcpTransportName         = "Streamable HTTP"
	mcpTransportDetail       = "POST /mcp · JSON-RPC 2.0"
	mcpReadOnlyErrorCode     = -32003
	mcpToolLogRetentionLimit = 500
)

var mcpSupportedProtocols = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

func mcpServerVersion() string {
	if Version == "" {
		return "dev"
	}
	return Version
}

func mcpProtocolSupported(v string) bool {
	for _, item := range mcpSupportedProtocols {
		if item == v {
			return true
		}
	}
	return false
}

type mcpToolProperty struct {
	Name        string
	Description string
	Schema      gin.H
}

type mcpToolSpec struct {
	Name          string
	Title         string
	Description   string
	Category      string
	CategoryLabel string
	ReadOnly      bool
	Destructive   bool
	Properties    []mcpToolProperty
	Required      []string
}

func mcpProp(name, desc string, schema gin.H) mcpToolProperty {
	return mcpToolProperty{Name: name, Description: desc, Schema: schema}
}

func mcpStr(name, desc string, max int) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "string", "maxLength": max})
}

func mcpText(name, desc string, max int) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "string", "maxLength": max})
}

func mcpFreeText(name, desc string) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "string"})
}

func mcpInt(name, desc string) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "integer", "minimum": 1})
}

func mcpNonNegInt(name, desc string) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "integer", "minimum": 0})
}

func mcpRangedInt(name, desc string, min, max int) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "integer", "minimum": min, "maximum": max})
}

func mcpPageProp() mcpToolProperty {
	return mcpProp("page", "页码，从 1 开始", gin.H{"type": "integer", "minimum": 1, "maximum": 100000})
}

func mcpPageSizeProp() mcpToolProperty {
	return mcpProp("page_size", "每页条数（1~100）", gin.H{"type": "integer", "minimum": 1, "maximum": 100})
}

func mcpEnumProp(name, desc string, values ...string) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "string", "enum": values})
}

func mcpBoolProp(name, desc string) mcpToolProperty {
	return mcpProp(name, desc, gin.H{"type": "boolean"})
}

func mcpIDsProp(name, desc string) mcpToolProperty {
	return mcpProp(name, desc, gin.H{
		"type": "array", "minItems": 1, "maxItems": 100,
		"items": gin.H{"type": "integer", "minimum": 1},
	})
}

func mcpPositionProp() mcpToolProperty {
	return mcpEnumProp("position", "排序位置：up 上移、down 下移、top 置顶、bottom 置底", "up", "down", "top", "bottom")
}

var mcpCategoryOrder = []struct {
	ID    string
	Label string
}{
	{"notes", "笔记"},
	{"search", "搜索"},
	{"folders", "文件夹"},
	{"tags", "标签"},
	{"attachments", "附件"},
	{"history", "历史版本"},
	{"shares", "分享"},
	{"trash", "回收站"},
	{"batch", "批量操作"},
	{"quota", "配额"},
}

var mcpToolSpecs = []mcpToolSpec{
	{
		Name: "note_list", Title: "列出笔记", Category: "notes", CategoryLabel: "笔记", ReadOnly: true,
		Description: "分页列出当前个人账号可见的笔记，可按关键词、标签、文件夹筛选并排序。",
		Properties: []mcpToolProperty{
			mcpPageProp(), mcpPageSizeProp(),
			mcpStr("q", "可选关键词过滤", 200),
			mcpStr("tag", "可选标签名过滤", 64),
			mcpNonNegInt("folder_id", "文件夹 ID，0 表示默认文件夹"),
			mcpEnumProp("sort_by", "排序字段", "updated_at", "created_at", "title"),
		},
	},
	{
		Name: "note_search", Title: "搜索笔记", Category: "search", CategoryLabel: "搜索", ReadOnly: true,
		Description: "使用全文索引搜索可见笔记的标题与正文，返回分页结果。",
		Properties: []mcpToolProperty{
			mcpStr("q", "搜索关键词（必填）", 200), mcpPageProp(), mcpPageSizeProp(),
		},
		Required: []string{"q"},
	},
	{
		Name: "note_recent", Title: "最近笔记", Category: "notes", CategoryLabel: "笔记", ReadOnly: true,
		Description: "按更新时间倒序列出最近编辑的可见笔记。",
		Properties: []mcpToolProperty{
			mcpRangedInt("limit", "返回条数（1~100，默认 20）", 1, 100),
		},
	},
	{
		Name: "note_get", Title: "读取笔记", Category: "notes", CategoryLabel: "笔记", ReadOnly: true,
		Description: "读取指定笔记的标题、HTML 正文、标签、文件夹、置顶状态与当前版本号。",
		Properties:  []mcpToolProperty{mcpInt("id", "笔记 ID（必填）")},
		Required:    []string{"id"},
	},
	{
		Name: "note_create", Title: "创建笔记", Category: "notes", CategoryLabel: "笔记",
		Description: "创建一篇新笔记，支持 HTML 正文、标签与可选文件夹。",
		Properties: []mcpToolProperty{
			mcpStr("title", "笔记标题（必填）", 200),
			mcpFreeText("content", "HTML 正文内容"),
			mcpStr("tags", "逗号分隔的标签列表", 4000),
			mcpNonNegInt("folder_id", "目标文件夹 ID，0 或不填表示默认文件夹"),
		},
		Required: []string{"title"},
	},
	{
		Name: "note_update", Title: "更新笔记", Category: "notes", CategoryLabel: "笔记",
		Description: "使用当前版本号乐观锁完整替换笔记内容；版本过期会返回冲突而不会覆盖。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpStr("title", "新标题（必填）", 200),
			mcpFreeText("content", "新的 HTML 正文（必填）"),
			mcpStr("tags", "新的标签列表，可为空字符串（必填）", 4000),
			mcpInt("version", "当前版本号（必填）"),
		},
		Required: []string{"id", "title", "content", "tags", "version"},
	},
	{
		Name: "note_append", Title: "追加笔记内容", Category: "notes", CategoryLabel: "笔记",
		Description: "在当前正文末尾追加纯文本段落，不覆盖原内容；需要提供当前版本号。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpText("text", "追加的纯文本内容（必填）", 1<<20),
			mcpInt("version", "当前版本号（必填）"),
		},
		Required: []string{"id", "text", "version"},
	},
	{
		Name: "note_move", Title: "移动笔记", Category: "notes", CategoryLabel: "笔记",
		Description: "将笔记移动到指定文件夹；folder_id 为 0 时移回默认文件夹。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpNonNegInt("folder_id", "目标文件夹 ID，0 表示默认文件夹（必填）"),
		},
		Required: []string{"id", "folder_id"},
	},
	{
		Name: "note_pin", Title: "置顶笔记", Category: "notes", CategoryLabel: "笔记",
		Description: "置顶或取消置顶指定笔记。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpBoolProp("is_pinned", "是否置顶（必填）"),
		},
		Required: []string{"id", "is_pinned"},
	},
	{
		Name: "note_copy", Title: "复制笔记", Category: "notes", CategoryLabel: "笔记",
		Description: "复制指定笔记为新副本，可指定目标文件夹。",
		Properties: []mcpToolProperty{
			mcpInt("id", "源笔记 ID（必填）"),
			mcpNonNegInt("folder_id", "目标文件夹 ID，0 或不填表示默认文件夹"),
		},
		Required: []string{"id"},
	},
	{
		Name: "folder_list", Title: "列出文件夹", Category: "folders", CategoryLabel: "文件夹", ReadOnly: true,
		Description: "列出当前账号的文件夹树及各文件夹信息。",
		Properties:  []mcpToolProperty{},
	},
	{
		Name: "folder_create", Title: "创建文件夹", Category: "folders", CategoryLabel: "文件夹",
		Description: "创建文件夹，可指定父文件夹（最多 3 层）。",
		Properties: []mcpToolProperty{
			mcpStr("name", "文件夹名称（必填）", 64),
			mcpInt("parent_id", "父文件夹 ID，不填表示顶层"),
		},
		Required: []string{"name"},
	},
	{
		Name: "folder_update", Title: "更新文件夹", Category: "folders", CategoryLabel: "文件夹",
		Description: "重命名文件夹或调整其排序位置。",
		Properties: []mcpToolProperty{
			mcpInt("id", "文件夹 ID（必填）"),
			mcpStr("name", "新名称", 64),
			mcpPositionProp(),
		},
		Required: []string{"id"},
	},
	{
		Name: "folder_delete", Title: "删除文件夹", Category: "folders", CategoryLabel: "文件夹", Destructive: true,
		Description: "删除空文件夹；文件夹内仍有笔记或子文件夹时会拒绝。",
		Properties:  []mcpToolProperty{mcpInt("id", "文件夹 ID（必填）")},
		Required:    []string{"id"},
	},
	{
		Name: "tag_list", Title: "列出标签", Category: "tags", CategoryLabel: "标签", ReadOnly: true,
		Description: "列出当前账号可见笔记使用的标签及排序。",
		Properties:  []mcpToolProperty{},
	},
	{
		Name: "tag_create", Title: "创建标签", Category: "tags", CategoryLabel: "标签",
		Description: "创建一个新标签。",
		Properties:  []mcpToolProperty{mcpStr("name", "标签名称（必填）", 32)},
		Required:    []string{"name"},
	},
	{
		Name: "tag_rename", Title: "重命名标签", Category: "tags", CategoryLabel: "标签",
		Description: "在所有可见笔记中把旧标签重命名为新标签。",
		Properties: []mcpToolProperty{
			mcpStr("old_tag", "原标签名（必填）", 32),
			mcpStr("new_tag", "新标签名（必填）", 32),
		},
		Required: []string{"old_tag", "new_tag"},
	},
	{
		Name: "tag_move", Title: "调整标签排序", Category: "tags", CategoryLabel: "标签",
		Description: "上移、下移、置顶或置底指定标签。",
		Properties: []mcpToolProperty{
			mcpStr("tag", "标签名称（必填）", 32),
			mcpPositionProp(),
		},
		Required: []string{"tag", "position"},
	},
	{
		Name: "tag_delete", Title: "删除标签", Category: "tags", CategoryLabel: "标签", Destructive: true,
		Description: "从所有可见笔记中移除指定标签。",
		Properties:  []mcpToolProperty{mcpStr("tag", "标签名称（必填）", 32)},
		Required:    []string{"tag"},
	},
	{
		Name: "attachment_list", Title: "列出附件", Category: "attachments", CategoryLabel: "附件", ReadOnly: true,
		Description: "分页列出当前账号的附件元数据及关联笔记。",
		Properties: []mcpToolProperty{
			mcpPageProp(), mcpPageSizeProp(), mcpInt("note_id", "可选，仅列出关联到该笔记的附件"),
		},
	},
	{
		Name: "attachment_download", Title: "下载附件", Category: "attachments", CategoryLabel: "附件", ReadOnly: true,
		Description: "以 base64 返回当前账号拥有的附件内容，单文件上限 8 MiB。",
		Properties:  []mcpToolProperty{mcpStr("filename", "附件存储文件名（必填）", 255)},
		Required:    []string{"filename"},
	},
	{
		Name: "attachment_upload", Title: "上传附件", Category: "attachments", CategoryLabel: "附件",
		Description: "上传文件并返回附件元数据与链接地址；base64 解码后单文件上限 8 MiB。",
		Properties: []mcpToolProperty{
			mcpStr("filename", "带扩展名的原始文件名（必填）", 255),
			mcpProp("data", "文件内容的 base64 编码（必填）", gin.H{"type": "string", "maxLength": 12 << 20}),
		},
		Required: []string{"filename", "data"},
	},
	{
		Name: "attachment_link", Title: "插入附件链接", Category: "attachments", CategoryLabel: "附件",
		Description: "基于当前笔记版本号，将已有附件作为附件卡片追加到笔记正文。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpInt("version", "当前版本号（必填）"),
			mcpStr("filename", "附件存储文件名（必填）", 255),
			mcpStr("label", "卡片显示名称（必填）", 200),
		},
		Required: []string{"id", "version", "filename", "label"},
	},
	{
		Name: "attachment_delete", Title: "删除附件", Category: "attachments", CategoryLabel: "附件", Destructive: true,
		Description: "删除未被任何笔记、历史或回收站引用的自有附件。",
		Properties:  []mcpToolProperty{mcpStr("filename", "附件存储文件名（必填）", 255)},
		Required:    []string{"filename"},
	},
	{
		Name: "history_list", Title: "列出历史版本", Category: "history", CategoryLabel: "历史版本", ReadOnly: true,
		Description: "分页列出指定笔记的历史版本摘要。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"), mcpPageProp(), mcpPageSizeProp(),
		},
		Required: []string{"id"},
	},
	{
		Name: "history_get", Title: "读取历史版本", Category: "history", CategoryLabel: "历史版本", ReadOnly: true,
		Description: "读取指定笔记某个历史版本的标题、正文与元数据。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpInt("history_id", "历史版本 ID（必填）"),
		},
		Required: []string{"id", "history_id"},
	},
	{
		Name: "history_restore", Title: "恢复历史版本", Category: "history", CategoryLabel: "历史版本", Destructive: true,
		Description: "使用当前笔记版本号，将笔记恢复为指定历史版本；版本过期会返回冲突。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpInt("history_id", "历史版本 ID（必填）"),
			mcpInt("version", "当前版本号（必填）"),
		},
		Required: []string{"id", "history_id", "version"},
	},
	{
		Name: "share_list", Title: "列出分享链接", Category: "shares", CategoryLabel: "分享", ReadOnly: true,
		Description: "列出指定笔记已创建的公开只读分享链接及访问统计。",
		Properties:  []mcpToolProperty{mcpInt("id", "笔记 ID（必填）")},
		Required:    []string{"id"},
	},
	{
		Name: "share_create", Title: "创建分享链接", Category: "shares", CategoryLabel: "分享",
		Description: "为未加密笔记创建公开只读分享链接，可指定有效天数（1~30）。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpRangedInt("expires_in_days", "有效天数（1~30，不填默认 7 天）", 1, 30),
		},
		Required: []string{"id"},
	},
	{
		Name: "share_revoke", Title: "撤销分享链接", Category: "shares", CategoryLabel: "分享", Destructive: true,
		Description: "撤销指定笔记的某个公开分享链接，使其立即不可访问。",
		Properties: []mcpToolProperty{
			mcpInt("id", "笔记 ID（必填）"),
			mcpInt("share_id", "分享链接 ID（必填）"),
		},
		Required: []string{"id", "share_id"},
	},
	{
		Name: "trash_list", Title: "列出回收站", Category: "trash", CategoryLabel: "回收站", ReadOnly: true,
		Description: "分页列出回收站中的笔记。",
		Properties:  []mcpToolProperty{mcpPageProp(), mcpPageSizeProp()},
	},
	{
		Name: "note_trash", Title: "移入回收站", Category: "trash", CategoryLabel: "回收站",
		Description: "将笔记移入回收站（软删除，可恢复）。",
		Properties:  []mcpToolProperty{mcpInt("id", "笔记 ID（必填）")},
		Required:    []string{"id"},
	},
	{
		Name: "note_restore", Title: "从回收站恢复", Category: "trash", CategoryLabel: "回收站",
		Description: "从回收站恢复指定笔记。",
		Properties:  []mcpToolProperty{mcpInt("id", "笔记 ID（必填）")},
		Required:    []string{"id"},
	},
	{
		Name: "note_delete_permanent", Title: "永久删除笔记", Category: "trash", CategoryLabel: "回收站", Destructive: true,
		Description: "永久删除回收站中的指定笔记，操作不可恢复。",
		Properties:  []mcpToolProperty{mcpInt("id", "笔记 ID（必填）")},
		Required:    []string{"id"},
	},
	{
		Name: "trash_empty", Title: "清空回收站", Category: "trash", CategoryLabel: "回收站", Destructive: true,
		Description: "永久删除回收站中的全部笔记，操作不可恢复。",
		Properties:  []mcpToolProperty{},
	},
	{
		Name: "note_batch_delete", Title: "批量移入回收站", Category: "batch", CategoryLabel: "批量操作", Destructive: true,
		Description: "批量将多篇笔记移入回收站（最多 100 篇）。",
		Properties:  []mcpToolProperty{mcpIDsProp("ids", "笔记 ID 数组（1~100 个，必填）")},
		Required:    []string{"ids"},
	},
	{
		Name: "note_batch_move", Title: "批量移动笔记", Category: "batch", CategoryLabel: "批量操作",
		Description: "批量将多篇笔记移动到指定文件夹（最多 100 篇）。",
		Properties: []mcpToolProperty{
			mcpIDsProp("ids", "笔记 ID 数组（1~100 个，必填）"),
			mcpNonNegInt("folder_id", "目标文件夹 ID，0 表示默认文件夹（必填）"),
		},
		Required: []string{"ids", "folder_id"},
	},
	{
		Name: "quota_get", Title: "查询配额", Category: "quota", CategoryLabel: "配额", ReadOnly: true,
		Description: "查询当前个人账号的笔记数量、存储占用及对应上限。",
		Properties:  []mcpToolProperty{},
	},
}

func mcpToolSchema(t mcpToolSpec) gin.H {
	props := gin.H{}
	for _, prop := range t.Properties {
		props[prop.Name] = prop.Schema
	}
	required := t.Required
	if required == nil {
		required = []string{}
	}
	return gin.H{
		"name":        t.Name,
		"title":       t.Title,
		"description": t.Description,
		"inputSchema": gin.H{
			"type":                 "object",
			"properties":           props,
			"required":             required,
			"additionalProperties": false,
		},
		"annotations": gin.H{
			"readOnlyHint":    t.ReadOnly,
			"destructiveHint": t.Destructive,
		},
	}
}

func mcpTools() []gin.H {
	tools := make([]gin.H, 0, len(mcpToolSpecs))
	for _, spec := range mcpToolSpecs {
		tools = append(tools, mcpToolSchema(spec))
	}
	return tools
}

func mcpToolSpecByName(name string) (mcpToolSpec, bool) {
	for _, spec := range mcpToolSpecs {
		if spec.Name == name {
			return spec, true
		}
	}
	return mcpToolSpec{}, false
}

func mcpCanonicalToolName(name string) string {
	if _, ok := mcpToolSpecByName(name); ok {
		return name
	}
	return "unknown"
}

func mcpIsRequired(spec mcpToolSpec, name string) bool {
	for _, req := range spec.Required {
		if req == name {
			return true
		}
	}
	return false
}

func mcpToolAdminView(spec mcpToolSpec) gin.H {
	params := make([]gin.H, 0, len(spec.Properties))
	for _, prop := range spec.Properties {
		params = append(params, gin.H{
			"name":        prop.Name,
			"description": prop.Description,
			"required":    mcpIsRequired(spec, prop.Name),
			"schema":      prop.Schema,
		})
	}
	return gin.H{
		"name":           spec.Name,
		"title":          spec.Title,
		"description":    spec.Description,
		"category":       spec.Category,
		"category_label": spec.CategoryLabel,
		"read_only":      spec.ReadOnly,
		"destructive":    spec.Destructive,
		"parameters":     params,
		"input_schema":   mcpToolSchema(spec)["inputSchema"],
	}
}

func mcpAdminToolViews() []gin.H {
	views := make([]gin.H, 0, len(mcpToolSpecs))
	for _, spec := range mcpToolSpecs {
		views = append(views, mcpToolAdminView(spec))
	}
	return views
}

func mcpCategoryViews() []gin.H {
	counts := map[string]int{}
	for _, spec := range mcpToolSpecs {
		counts[spec.Category]++
	}
	views := make([]gin.H, 0, len(mcpCategoryOrder))
	for _, cat := range mcpCategoryOrder {
		names := make([]string, 0, counts[cat.ID])
		for _, spec := range mcpToolSpecs {
			if spec.Category == cat.ID {
				names = append(names, spec.Name)
			}
		}
		views = append(views, gin.H{
			"id":         cat.ID,
			"label":      cat.Label,
			"tool_count": counts[cat.ID],
			"tool_names": names,
		})
	}
	return views
}

func mcpReadOnlyToolCount() int {
	count := 0
	for _, spec := range mcpToolSpecs {
		if spec.ReadOnly {
			count++
		}
	}
	return count
}

func mcpReadOnlyTools() []gin.H {
	tools := make([]gin.H, 0, mcpReadOnlyToolCount())
	for _, spec := range mcpToolSpecs {
		if spec.ReadOnly {
			tools = append(tools, mcpToolSchema(spec))
		}
	}
	return tools
}
