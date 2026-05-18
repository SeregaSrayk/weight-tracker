package csvexport

import (
	"encoding/csv"
	"os"
	"strconv"
	"strings"
	"time"

	"weight-tracker/internal/models"
)

// Export writes measurements to a UTF-8 CSV file with a BOM so Excel opens it cleanly.
func Export(path string, items []models.Measurement) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}

	w := csv.NewWriter(f)
	defer w.Flush()

	if err := w.Write([]string{"date", "weight_kg", "note", "photos"}); err != nil {
		return err
	}
	for _, m := range items {
		date := time.Unix(m.Date, 0).Format("2006-01-02")
		row := []string{
			date,
			strconv.FormatFloat(m.Weight, 'f', 2, 64),
			m.Note,
			strings.Join(m.PhotoPaths, ";"),
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}
