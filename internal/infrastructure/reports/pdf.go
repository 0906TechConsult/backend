// Package reports generates pure-Go PDF accountability reports.
package reports

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/0906TechConsult/backend/internal/domain"
)

// GenerateClientReportPDF renders a valid, single-page PDF 1.4 executive value & usage report
// in plain-English business terms with zero external C/Go dependencies.
func GenerateClientReportPDF(clientName, platformURL string, sum domain.ClientReportSummary) []byte {
	lines := []string{
		"0906 TECHNOLOGIES - CLIENT ACCOUNTABILITY & VALUE REPORT",
		"----------------------------------------------------------------",
		fmt.Sprintf("Client: %s", sanitizePDFText(clientName)),
		fmt.Sprintf("Platform: %s", sanitizePDFText(platformURL)),
		fmt.Sprintf("Reporting Period: %s", sanitizePDFText(sum.PeriodLabel)),
		"",
		"1. SERVICE RELIABILITY",
		fmt.Sprintf("   Status: %s", sanitizePDFText(sum.ServiceStatusLabel)),
		fmt.Sprintf("   Platform Uptime: %.2f%%", sum.AvailabilityPct),
		fmt.Sprintf("   Incidents Resolved: %d", sum.IncidentsResolved),
		"",
		"2. WHERE YOUR SUBSCRIPTION VALUE GOES (RESOURCE USAGE)",
		fmt.Sprintf("   Database Storage Used: %.2f MB", sum.DatabaseStorageMB),
		fmt.Sprintf("   Media & Files Stored: %.2f MB", sum.MediaStorageMB),
		fmt.Sprintf("   Data / Bandwidth Consumed: %.2f GB", sum.DataConsumedGB),
		fmt.Sprintf("   Customer Requests Served: %d", sum.CustomerRequests),
		fmt.Sprintf("   Daily Backups Completed: %d", sum.BackupsCompleted),
		fmt.Sprintf("   Emails & Alerts Delivered: %d", sum.EmailsDelivered),
		"",
		"3. BEHIND-THE-SCENES ENGINEERING CARE",
		fmt.Sprintf("   Engineering & Maintenance Care Delivered: %.1f hours", sum.EngineeringCareHours),
	}

	if len(sum.KeyImprovements) > 0 {
		lines = append(lines, "   Recent Improvements:")
		for _, imp := range sum.KeyImprovements {
			if len(imp) > 84 {
				imp = imp[:81] + "..."
			}
			lines = append(lines, "   - "+sanitizePDFText(imp))
		}
	}

	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 11 Tf\n50 750 Td\n16 TL\n")
	for i, line := range lines {
		switch i {
		case 0:
			stream.WriteString("/F2 13 Tf\n")
		case 1:
			stream.WriteString("/F1 10 Tf\n")
		}
		fmt.Fprintf(&stream, "(%s) Tj T*\n", escapePDFString(line))
	}
	stream.WriteString("ET\n")
	streamBytes := stream.Bytes()

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")

	offsets := make([]int, 6)
	writeObj := func(id int, body string) {
		offsets[id] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> >>")
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(streamBytes), string(streamBytes)))
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	offsets = append(offsets, pdf.Len())
	fmt.Fprintf(&pdf, "6 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>\nendobj\n")

	xrefPos := pdf.Len()
	pdf.WriteString("xref\n0 7\n0000000000 65535 f \n")
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 7 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefPos)
	return pdf.Bytes()
}

func escapePDFString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	return r.Replace(s)
}

func sanitizePDFText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	return b.String()
}
