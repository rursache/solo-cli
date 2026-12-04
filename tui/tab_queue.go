package tui

import (
	"fmt"

	"solo-cli/client"
)

func (m Model) renderQueue() string {
	if m.queue == nil || len(m.queue.Items) == 0 {
		return m.emptyList("No documents in queue")
	}

	documentWidth := m.fillWidth(40, 20)
	header := fmt.Sprintf("%-4s %-10s %-9s %-14s %s", "Days", "Ready", "Source", "Total", padTruncate("Document", documentWidth))

	return m.renderList(len(m.queue.Items), header, func(i int) string {
		q := m.queue.Items[i]
		name := q.Name()
		if q.PartyName != nil && *q.PartyName != "" {
			name = *q.PartyName + " - " + name
		}
		return fmt.Sprintf("%-4d %-10s %-9s %-14s %s",
			q.DaysWaiting,
			dateOnly(q.EstimatedReadyOn),
			queueSource(q),
			truncate(queueTotal(q), 14),
			m.cell(name, documentWidth, i == m.cursor),
		)
	})
}

func queueSource(q client.ProcessingDocument) string {
	if q.IsEFactura() {
		return "e-Factura"
	}
	return "upload"
}

func queueTotal(q client.ProcessingDocument) string {
	if q.Total == nil {
		return ""
	}
	cur := ""
	if q.CurrencyCode != nil {
		cur = " " + *q.CurrencyCode
	}
	return fmt.Sprintf("%.2f%s", *q.Total, cur)
}
