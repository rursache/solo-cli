package tui

import (
	"os"

	"solo-cli/client"
	"solo-cli/config"
	"solo-cli/taxes"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/lipgloss"
)

type Tab int

const (
	TabDashboard Tab = iota
	TabRevenues
	TabExpenses
	TabEFactura
	TabQueue
	TabTaxes
	TabChart
)

const tabCount = 7

func (t Tab) String() string {
	switch t {
	case TabDashboard:
		return "Dashboard"
	case TabRevenues:
		return "Revenues"
	case TabExpenses:
		return "Expenses"
	case TabEFactura:
		return "e-Factura"
	case TabQueue:
		return "Queue"
	case TabTaxes:
		return "Taxes"
	case TabChart:
		return "Chart"
	default:
		return "Unknown"
	}
}

type Model struct {
	client    *client.Client
	activeTab Tab
	width     int
	height    int
	year      int
	maxYear   int

	summary          *client.Summary
	company          *client.CompanyInfo
	caenCodes        []client.CAENCode
	alerts           []client.Alert
	declaration      *client.TaxDeclarationDashboard
	revenues         *client.RevenueListResponse
	expenses         *client.ExpenseListResponse
	rejected         *client.RejectedDocumentResponse
	rejectedRevenues *client.RejectedRevenueResponse
	queue            *client.ProcessingDocumentResponse
	efactura         *client.EFacturaListResponse
	taxBreakdown     *taxes.TaxBreakdown
	taxConfig        *config.TaxConfig
	taxEstimate      *client.TaxEstimate
	estimateYear     int

	loading        bool
	err            error
	spinner        spinner.Model
	cursor         int
	detailOpen     bool
	searching      bool
	searchInput    string
	searchQuery    string
	searchSeq      int
	marqueeOffset  int
	viewportOffset int
	viewportSize   int
	taxesScroll    int
	taxesLines     int
	fetchingMore   bool
	listGen        int
	listMore       [tabCount]bool
	demoMode       bool
	confirmDelete  *client.ProcessingDocument
	notice         string
	debugMouse     bool
	lastMouse      string

	pageSize int
}

type summaryMsg *client.Summary
type companyMsg *client.CompanyInfo
type caenMsg []client.CAENCode
type alertsMsg []client.Alert
type declarationMsg *client.TaxDeclarationDashboard
type revenuesMsg *client.RevenueListResponse
type expensesMsg *client.ExpenseListResponse
type rejectedMsg *client.RejectedDocumentResponse
type rejectedRevenuesMsg *client.RejectedRevenueResponse
type queueMsg *client.ProcessingDocumentResponse
type efacturaMsg *client.EFacturaListResponse
type errMsg error

type taxEstimateMsg struct {
	year int
	est  *client.TaxEstimate
}
type deleteSuccessMsg struct{ code string }

type revenuesPageMsg struct {
	resp *client.RevenueListResponse
	gen  int
}
type expensesPageMsg struct {
	resp *client.ExpenseListResponse
	gen  int
}
type queuePageMsg struct {
	resp *client.ProcessingDocumentResponse
	gen  int
}
type efacturaPageMsg struct {
	resp *client.EFacturaListResponse
	gen  int
}

func newSpinner() spinner.Model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#7C3AED"))
	return s
}

func NewModel(c *client.Client, pageSize int) Model {
	if pageSize <= 0 {
		pageSize = 100
	}

	taxCfg, _ := config.LoadTaxes()

	return Model{
		client:       c,
		activeTab:    TabDashboard,
		spinner:      newSpinner(),
		loading:      true,
		pageSize:     pageSize,
		viewportSize: 10,
		taxConfig:    taxCfg,
		debugMouse:   os.Getenv("SOLO_MOUSE_DEBUG") != "",
	}
}

func NewDemoModel() Model {
	demoSummary := client.GetDemoSummary()
	taxCfg := config.DefaultTaxConfig()
	taxBreakdown := taxes.Calculate(demoSummary.TotalRevenues, demoSummary.TotalDeductibleExpenses, taxCfg)

	return Model{
		activeTab:        TabDashboard,
		spinner:          newSpinner(),
		loading:          false,
		pageSize:         100,
		viewportSize:     10,
		demoMode:         true,
		year:             demoSummary.Year,
		maxYear:          demoSummary.Year,
		debugMouse:       os.Getenv("SOLO_MOUSE_DEBUG") != "",
		taxConfig:        taxCfg,
		taxBreakdown:     taxBreakdown,
		taxEstimate:      client.GetDemoTaxEstimate(demoSummary.Year),
		estimateYear:     demoSummary.Year,
		summary:          demoSummary,
		company:          client.GetDemoCompany(),
		caenCodes:        client.GetDemoCAENCodes(),
		alerts:           client.GetDemoAlerts().Active(),
		declaration:      client.GetDemoTaxDeclaration(),
		revenues:         client.GetDemoRevenues(),
		expenses:         client.GetDemoExpenses(),
		rejected:         client.GetDemoRejectedDocuments(),
		rejectedRevenues: client.GetDemoRejectedRevenues(),
		queue:            client.GetDemoQueue(),
		efactura:         client.GetDemoEFactura(),
	}
}
