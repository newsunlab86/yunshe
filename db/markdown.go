package db

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/newsunlab86/yunshe/storage"
	"gopkg.in/yaml.v2"
)

type Record struct {
	Storage storage.Storage
	Remote  string
	UserID  string
}

func ParseMarkdownData(s storage.Storage, mdFilePath string, meta interface{}) (bool, string, error) {
	if !strings.HasSuffix(mdFilePath, ".md") {
		mdFilePath += ".md"
	}

	file, err := s.ReadFile(mdFilePath)
	if err != nil {
		return false, "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var (
		inFrontMatter bool
		metaLines     []string
		bodyLines     []string
		separatorCnt  int
	)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "---" {
			separatorCnt++
			if separatorCnt == 1 {
				inFrontMatter = true
				continue
			}
			if separatorCnt == 2 {
				inFrontMatter = false
				continue
			}
		}

		if inFrontMatter && separatorCnt == 1 {
			metaLines = append(metaLines, scanner.Text())
		} else if !inFrontMatter && separatorCnt >= 2 {
			bodyLines = append(bodyLines, scanner.Text())
		}
	}

	if err := scanner.Err(); err != nil {
		return false, "", fmt.Errorf("Read markdown data file failed: %w", err)
	}

	if separatorCnt < 2 || len(metaLines) == 0 {
		return false, strings.Join(bodyLines, "\n"), nil
	}

	metaStr := strings.Join(metaLines, "\n")
	if err := yaml.Unmarshal([]byte(metaStr), meta); err != nil {
		return false, "", fmt.Errorf("Parse markdown meta data failed: %w, content: %s", err, metaStr)
	}

	return true, strings.Join(bodyLines, "\n"), nil
}

func UpdateMarkdownMeta(s storage.Storage, mdFilePath string, newMeta interface{}, newBody string) error {
	if !strings.HasSuffix(mdFilePath, ".md") {
		mdFilePath += ".md"
	}

	newMetaYAML, err := yaml.Marshal(newMeta)
	if err != nil {
		return fmt.Errorf("marshal new meta to yaml failed: %w", err)
	}
	newMetaStr := string(newMetaYAML)

	var newContent strings.Builder
	newContent.WriteString("---\n")
	newContent.WriteString(newMetaStr)
	if !strings.HasSuffix(newMetaStr, "\n") {
		newContent.WriteString("\n")
	}
	newContent.WriteString("---\n")
	if newBody != "" {
		newContent.WriteString(newBody)
		if !strings.HasSuffix(newBody, "\n") {
			newContent.WriteString("\n")
		}
	}

	err = s.WriteFile(mdFilePath, strings.NewReader(newContent.String()))
	if err != nil {
		return fmt.Errorf("write new content to file failed: %w", err)
	}

	return nil
}

func CreateMarkdownFile(s storage.Storage, mdFilePath string, meta interface{}, body string) error {
	if !strings.HasSuffix(mdFilePath, ".md") {
		mdFilePath += ".md"
	}

	metaBytes, err := yaml.Marshal(meta)
	if err != nil {
		return fmt.Errorf("Serial Meta failed:%w", err)
	}
	metaStr := string(metaBytes)

	var mdContent strings.Builder
	mdContent.WriteString("---\n")
	mdContent.WriteString(metaStr)
	if !strings.HasSuffix(metaStr, "\n") {
		mdContent.WriteString("\n")
	}
	mdContent.WriteString("---\n")
	if body != "" {
		mdContent.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			mdContent.WriteString("\n")
		}
	}

	if err := s.WriteFile(mdFilePath, strings.NewReader(mdContent.String())); err != nil {
		return fmt.Errorf("Write Markdown filed failed: %w", err)
	}

	fmt.Printf("Markdown file created: %s\n", mdFilePath)
	return nil
}
