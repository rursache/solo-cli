package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"solo-cli/client"
)

const revenuesUsage = "Usage: solo-cli revenues [queue | rejected | delete <id or code> [-y]]"

func runRevenuesCmd(args []string) {
	if len(args) == 0 {
		withPagedClient(runRevenues)
		return
	}
	switch args[0] {
	case "queue", "queued", "q", "rejected":
		if len(args) > 1 {
			exitErr(fmt.Errorf("unexpected argument %q\n%s", args[1], revenuesUsage))
		}
		c, cfg := setupClient()
		if args[0] == "rejected" {
			listRejectedRevenues(c, cfg.PageSize)
		} else {
			listQueuedRevenues(c, cfg.PageSize)
		}
	case "delete", "del", "rm":
		flags, err := parseCmdFlags(args[1:])
		if err != nil {
			exitErr(err)
		}
		ref, err := parseRevenueDocumentRef(flags.Args)
		if err != nil {
			exitErr(err)
		}
		c, cfg := setupClient()
		if err := deleteRevenueDocument(c, cfg.PageSize, ref, flags.Yes); err != nil {
			exitErr(err)
		}
	default:
		exitErr(fmt.Errorf("unknown revenues subcommand %q\n%s", args[0], revenuesUsage))
	}
}

func warnRejectedRevenues(c *client.Client, pageSize int) {
	rejected, err := c.ListAllRejectedRevenues(pageSize)
	if lookupErr(err) != nil || len(rejected) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "⚠️  %d rejected revenue document(s):\n", len(rejected))
	for _, r := range rejected {
		fmt.Fprintf(os.Stderr, "   • %s - %s%s\n", r.DocumentName, r.Reason, rejectedRef(r.Id, r.Code()))
	}
	fmt.Fprintln(os.Stderr)
}

func listQueuedRevenues(c *client.Client, pageSize int) {
	for _, q := range listed(c.ListAllQueuedRevenues(pageSize, "")) {
		overdue := ""
		if q.IsOverdue {
			overdue = "OVERDUE"
		}
		fmt.Printf("%s\t%d days\t%s\t(ID: %d)%s\n", q.DocumentName, q.DaysPassed, overdue, q.Id, lastColumn(q.Code()))
	}
}

func listRejectedRevenues(c *client.Client, pageSize int) {
	for _, r := range listed(c.ListAllRejectedRevenues(pageSize)) {
		fmt.Printf("%s\t%s\t(ID: %d)%s\n", r.DocumentName, r.Reason, r.Id, lastColumn(r.Code()))
	}
}

func parseRevenueDocumentRef(args []string) (string, error) {
	if len(args) == 1 && strings.HasPrefix(args[0], "findoc_") {
		return args[0], nil
	}
	id, err := parseDocumentID(args, "solo-cli revenues delete <id or findoc_ code> [-y]")
	if err != nil {
		return "", err
	}
	return strconv.Itoa(id), nil
}

type revenueDocument struct {
	name   string
	id     int
	findoc string
}

func (d revenueDocument) matches(ref string) bool {
	return ref == strconv.Itoa(d.id) || (d.findoc != "" && ref == d.findoc)
}

func deleteRevenueDocument(c *client.Client, pageSize int, ref string, yes bool) error {
	doc, err := findRevenueDocument(c, pageSize, ref)
	if err != nil {
		return err
	}
	label := fmt.Sprintf("ID %d", doc.id)
	if doc.findoc != "" {
		label = doc.findoc
	}
	if err := confirm(fmt.Sprintf("Delete revenue document %s (%s)?", doc.name, label), yes); err != nil {
		return err
	}
	if doc.findoc != "" {
		err = c.DeleteProcessingDocument(doc.findoc)
	} else {
		err = c.DeleteRevenueDocument(doc.id)
	}
	if err != nil {
		return err
	}
	fmt.Println("Document deleted")
	return nil
}

func findRevenueDocument(c *client.Client, pageSize int, ref string) (revenueDocument, error) {
	queue, err := c.ListAllQueuedRevenues(pageSize, "")
	if err := lookupErr(err); err != nil {
		return revenueDocument{}, err
	}
	for _, q := range queue {
		if d := (revenueDocument{q.DocumentName, q.Id, q.DocumentUniqueCode}); d.matches(ref) {
			return d, nil
		}
	}
	rejected, err := c.ListAllRejectedRevenues(pageSize)
	if err := lookupErr(err); err != nil {
		return revenueDocument{}, err
	}
	for _, r := range rejected {
		if d := (revenueDocument{r.DocumentName, r.Id, r.DocumentUniqueCode}); d.matches(ref) {
			return d, nil
		}
	}
	if strings.HasPrefix(ref, "findoc_") {
		return revenueDocument{}, fmt.Errorf("no queued or rejected revenue document %s, see solo-cli revenues queue and revenues rejected", ref)
	}
	return revenueDocument{}, fmt.Errorf("no queued or rejected revenue document with ID %s, see solo-cli revenues queue and revenues rejected", ref)
}
