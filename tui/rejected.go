package tui

import (
	"fmt"
	"strings"
)

const maxRejectedShown = 3

type rejectedLine struct {
	name   string
	reason string
}

func (m Model) rejectedDocs() (string, []rejectedLine) {
	switch m.activeTab {
	case TabExpenses:
		if m.rejected != nil {
			docs := make([]rejectedLine, len(m.rejected.Items))
			for i, r := range m.rejected.Items {
				docs[i] = rejectedLine{r.Name(), r.Reason()}
			}
			return "expense document", docs
		}
	case TabRevenues:
		if m.rejectedRevenues != nil {
			docs := make([]rejectedLine, len(m.rejectedRevenues.Items))
			for i, r := range m.rejectedRevenues.Items {
				docs[i] = rejectedLine{r.DocumentName, r.Reason}
			}
			return "revenue document", docs
		}
	}
	return "", nil
}

func (m Model) rejectedBlockHeight() int {
	_, docs := m.rejectedDocs()
	if len(docs) == 0 {
		return 0
	}
	h := min(len(docs), maxRejectedShown) + 2
	if len(docs) > maxRejectedShown {
		h++
	}
	return h
}

func (m Model) renderRejectedBlock() string {
	noun, docs := m.rejectedDocs()
	if len(docs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(ErrorStyle.Render(fmt.Sprintf("⚠️  %d rejected %s(s):", len(docs), noun)))
	b.WriteString("\n")
	for _, r := range docs[:min(len(docs), maxRejectedShown)] {
		line := fmt.Sprintf("   • %s - %s", truncate(r.name, 30), truncate(r.reason, 50))
		b.WriteString(WarningStyle().Render(truncate(line, m.fillWidth(0, 20))))
		b.WriteString("\n")
	}
	if extra := len(docs) - maxRejectedShown; extra > 0 {
		b.WriteString(WarningStyle().Render(fmt.Sprintf("   • and %d more", extra)))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	return b.String()
}
