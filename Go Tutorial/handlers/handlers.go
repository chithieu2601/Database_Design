package handlers

import (
	"encoding/base64"
	"html/template"
	rdb "main/ridership_db"
	"main/utils"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

func HomeHandler(w http.ResponseWriter, r *http.Request) {
	// Get the selected chart from the query parameter
	selectedChart := r.URL.Query().Get("line")
	if selectedChart == "" {
		selectedChart = "red"
	}

	// Instantiate and open the SqliteRidershipDB
	var db rdb.RidershipDB = &rdb.SqliteRidershipDB{} // Sqlite implementation
	err := db.Open("../mbta.sqlite")                  // Open the SQLite database at the specified path
	if err != nil {
		// Respond with an error if the database connection fails
		http.Error(w, "Failed to connect to the database", http.StatusInternalServerError)
		return
	}
	defer db.Close() // Ensure the database connection is closed after use

	// Get the ridership data for the selected chart
	ridershipData, err := db.GetRidership(selectedChart)
	if err != nil {
		// Respond with an error if fetching ridership data fails
		http.Error(w, "Failed to get ridership data", http.StatusInternalServerError)
		return
	}

	// Generate a bar chart from the ridership data
	chartBytes, err := utils.GenerateBarChart(ridershipData)
	if err != nil {
		// Respond with an error if chart generation fails
		http.Error(w, "Failed to generate chart", http.StatusInternalServerError)
		return
	}

	// Convert the chart bytes to a base64-encoded string for embedding in HTML
	chartBase64 := base64.StdEncoding.EncodeToString(chartBytes)

	// Get the path to the HTML template file
	_, currentFilePath, _, _ := runtime.Caller(0)                                 // Get the current file path
	templateFile := filepath.Join(filepath.Dir(currentFilePath), "template.html") // Construct the path to the template file

	// Read and parse the HTML template file
	html, err := os.ReadFile(templateFile)
	if err != nil {
		// Respond with an error if reading the template file fails
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tmpl, err := template.New("line").Parse(string(html))
	if err != nil {
		// Respond with an error if parsing the template fails
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Create a struct to hold the data to be embedded in the HTML
	data := struct {
		Image string // Base64-encoded chart image
		Chart string // Selected chart name
	}{
		Image: "data:image/png;base64," + chartBase64, // Embed the base64 image data in a data URI
		Chart: selectedChart,                          // Include the selected chart name
	}

	// Execute the template with the provided data and write the response
	err = tmpl.Execute(w, data)
	if err != nil {
		// Respond with an error if template execution fails
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
