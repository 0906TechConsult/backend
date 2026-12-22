package reports_test

import (
	"bytes"
	"testing"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/reports"
)

func TestGenerateClientReportPDF(t *testing.T) {
	pdf := reports.GenerateClientReportPDF("Dexta Africa", "https://dextaafrica.com", domain.ClientReportSummary{
		PeriodLabel:          "Nov 22, 2026 to Dec 22, 2026",
		AvailabilityPct:      99.98,
		ServiceStatusLabel:   "Excellent - Your platform stayed online reliably",
		DatabaseStorageMB:    1420.5,
		MediaStorageMB:       480.2,
		DataConsumedGB:       18.4,
		CustomerRequests:     142500,
		BackupsCompleted:     30,
		EmailsDelivered:      12400,
		IncidentsResolved:    1,
		EngineeringCareHours: 6.5,
		KeyImprovements:      []string{"Applied security and speed updates"},
	})

	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4\n")) {
		t.Fatal("expected PDF-1.4 header")
	}
	if !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatal("expected EOF trailer")
	}
	if !bytes.Contains(pdf, []byte("Database Storage Used: 1420.50 MB")) {
		t.Fatal("expected database storage usage metric in PDF")
	}
}
