package email

import "github.com/newsunlab86/yunshe/common"

type EmailMessageExt struct {
	ID       string   `json:"id"`
	UID      uint32   `json:"uid"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	Cc       []string `json:"cc"`
	Bcc      []string `json:"bcc"`
	Body     string   `json:"body"`
	HTMLBody string   `json:"html_body"`
	Flags    []string `json:"flags"`
	Subject  string   `json:"subject"`
}

type EmailMessage struct {
	common.Object
	Ext EmailMessageExt `json:"Ext"`
}

type EmailAttachment struct {
	FileName    string `json:"file_name"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	ContentID   string `json:"content_id"`
	Content     []byte
}

type FetchEmailsRequest struct {
	common.ListRequest
	UID     uint32 `json:"-"` // fetch by uid
	UIDBody bool   `json:"-"`
}

type SearchEmailsRequest struct {
	common.SearchRequest
	From    string `json:"from"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	Since   string `json:"since"`
	Before  string `json:"before"`
	Unread  bool   `json:"unread"`
	Limit   int    `json:"limit"`
}

type SendEmailRequest struct {
	From        string                  `json:"from"`
	To          []string                `json:"to"`
	Cc          []string                `json:"cc"`
	Bcc         []string                `json:"bcc"`
	Subject     string                  `json:"subject"`
	Attachments []EmailAttachmentUpload `json:"attachments"`
}

type EmailAttachmentUpload struct {
	FileName    string `json:"file_name"`
	Content     []byte `json:"content"`
	ContentType string `json:"content_type"`
}
