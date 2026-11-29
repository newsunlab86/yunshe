package email

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime/quotedprintable"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-message"
	"github.com/newsunlab86/yunshe/common"
)

func parseBodyStructure(bs *imap.BodyStructure, partNum int, attachments *[]*EmailMessage) {
	if bs == nil {
		return
	}

	if len(bs.Parts) > 0 {
		for i, part := range bs.Parts {
			parseBodyStructure(part, partNum*10+i+1, attachments)
		}
		return
	}

	isAttachment := strings.Contains(bs.Disposition, "attachment")
	//isInline := strings.Contains(bs.Disposition, "inline")
	if !isAttachment {
		return
	}

	filename, _ := bs.Filename()
	if filename == "" && bs.DispositionParams != nil {
		filename = bs.DispositionParams["filename"]
	}
	if filename == "" {
		filename = fmt.Sprintf("untitled_%d", partNum)
	}

	*attachments = append(*attachments, &EmailMessage{
		Object: common.Object{
			Name:     filename,
			Size:     int64(bs.Size),
			MimeType: bs.MIMEType + "/" + bs.MIMESubType,
			Path:     filename,
			IsBucket: false,
			IsDir:    false,
			ModTime:  time.Now().Format(time.RFC3339),
		},
		Ext: EmailMessageExt{
			Subject: filename,
			Flags:   []string{},
		},
	})
}

func parseIMAPMessage(folder string, msg *imap.Message) (EmailMessage, error) {
	emailMsg := EmailMessage{
		Object: common.Object{
			IsBucket: false,
			IsDir:    false,
			MimeType: "newsun/email",
			ModTime:  msg.InternalDate.Format(time.RFC3339),
			Name:     fmt.Sprint(msg.Uid),
			Path:     folder + "/" + fmt.Sprint(msg.Uid),
		},
		Ext: EmailMessageExt{
			ID:      msg.Envelope.MessageId,
			UID:     msg.Uid,
			From:    formatAddress(msg.Envelope.From),
			To:      formatAddresses(msg.Envelope.To),
			Cc:      formatAddresses(msg.Envelope.Cc),
			Bcc:     formatAddresses(msg.Envelope.Bcc),
			Flags:   msg.Flags,
			Subject: msg.Envelope.Subject,
		},
	}

	var htmlContent string
	var textContent string

	if body := msg.GetBody(&imap.BodySectionName{}); body != nil {
		raw, _ := io.ReadAll(body)
		m, err := message.Read(bytes.NewReader(raw))
		if err == nil {
			walkMessageParts(m, &htmlContent, &textContent)
		}

		if htmlContent != "" {
			emailMsg.Ext.HTMLBody = htmlContent
		} else {
			emailMsg.Ext.Body = string(raw)
		}
	}

	return emailMsg, nil
}

func walkMessageParts(m *message.Entity, html, text *string) {
	if mr := m.MultipartReader(); mr != nil {
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			walkMessageParts(part, html, text)
		}
		return
	}

	body, _ := io.ReadAll(m.Body)
	content := string(body)
	ctype := m.Header.Get("Content-Type")

	if strings.Contains(strings.ToLower(ctype), "text/html") && *html == "" {
		*html = content
	}
	if strings.Contains(strings.ToLower(ctype), "text/plain") && *text == "" {
		*text = content
	}
}

func formatAddress(addrs []*imap.Address) string {
	if len(addrs) == 0 {
		return ""
	}
	addr := addrs[0]
	if addr.PersonalName == "" {
		return fmt.Sprintf("%s@%s", addr.MailboxName, addr.HostName)
	}
	return fmt.Sprintf("%s <%s@%s>", addr.PersonalName, addr.MailboxName, addr.HostName)
}

func formatAddresses(addrs []*imap.Address) []string {
	var res []string
	for _, a := range addrs {
		if a.PersonalName == "" {
			res = append(res, fmt.Sprintf("%s@%s", a.MailboxName, a.HostName))
		} else {
			res = append(res, fmt.Sprintf("%s <%s@%s>", a.PersonalName, a.MailboxName, a.HostName))
		}
	}
	return res
}

func decodeContent(content []byte, encoding string) ([]byte, error) {
	if len(content) == 0 {
		return []byte{}, nil
	}

	enc := strings.ToLower(strings.TrimSpace(encoding))
	b := bytes.NewBuffer(bytes.TrimSpace(content))

	switch enc {
	case "base64":
		dec := base64.NewDecoder(base64.StdEncoding, b)
		res, err := io.ReadAll(dec)
		if err != nil {
			return content, nil
		}
		return res, nil
	case "quoted-printable":
		dec := quotedprintable.NewReader(b)
		res, err := io.ReadAll(dec)
		if err != nil {
			return content, nil
		}
		return res, nil
	default:
		return content, nil
	}
}

func findAttachmentPart(bs *imap.BodyStructure, attachmentName string) string {
	if bs == nil {
		return ""
	}

	if len(bs.Parts) > 0 {
		for i, part := range bs.Parts {
			partNum := fmt.Sprintf("%d", i+1)
			if found := findAttachmentPartInSubPart(part, partNum, attachmentName); found != "" {
				return found
			}
		}
		return ""
	}

	if isTargetAttachmentByName(bs, attachmentName) {
		return "1" // Single part email
	}

	return ""
}

func findAttachmentPartInSubPart(bs *imap.BodyStructure, parentPartNum string, attachmentName string) string {
	if bs == nil {
		return ""
	}

	if len(bs.Parts) > 0 {
		for i, part := range bs.Parts {
			currentPartNum := fmt.Sprintf("%s.%d", parentPartNum, i+1)
			if found := findAttachmentPartInSubPart(part, currentPartNum, attachmentName); found != "" {
				return found
			}
		}
		return ""
	}

	if isTargetAttachmentByName(bs, attachmentName) {
		return parentPartNum
	}

	return ""
}

func isTargetAttachmentByName(bs *imap.BodyStructure, targetName string) bool {
	isAttachment := strings.Contains(strings.ToLower(bs.Disposition), "attachment")
	if !isAttachment {
		return false
	}

	filename, _ := bs.Filename()
	if filename == targetName {
		return true
	}

	if bs.DispositionParams != nil {
		if filenameParam := bs.DispositionParams["filename"]; filenameParam == targetName {
			return true
		}
		if filenameParam := bs.DispositionParams["filename*"]; filenameParam == targetName {
			return true
		}
	}

	if bs.Params != nil {
		if nameParam := bs.Params["name"]; nameParam == targetName {
			return true
		}
		if nameParam := bs.Params["name*"]; nameParam == targetName {
			return true
		}
	}

	return false
}

func getBodyStructurePart(bs *imap.BodyStructure, partNum string) *imap.BodyStructure {
	parts := strings.Split(partNum, ".")
	currentBs := bs

	for _, numStr := range parts {
		num, err := strconv.Atoi(numStr)
		if err != nil || currentBs == nil || num <= 0 || num > len(currentBs.Parts) {
			return nil
		}
		currentBs = currentBs.Parts[num-1]
	}

	return currentBs
}
