package ridershipDB

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
)

type CsvRidershipDB struct {
	idIdxMap      map[string]int
	csvFile       *os.File
	csvReader     *csv.Reader
	num_intervals int
}

// Open initializes the CsvRidershipDB by opening the CSV file and setting up the idIdxMap
func (c *CsvRidershipDB) Open(filePath string) error {
	c.num_intervals = 9

	// Create a map that maps MBTA's time period ids to indexes in the slice
	c.idIdxMap = make(map[string]int)
	for i := 1; i <= c.num_intervals; i++ {
		timePeriodID := fmt.Sprintf("time_period_%02d", i)
		c.idIdxMap[timePeriodID] = i - 1
	}

	// Create CSV reader
	csvFile, err := os.Open(filePath)
	if err != nil {
		return err
	}
	c.csvFile = csvFile
	c.csvReader = csv.NewReader(c.csvFile)

	return nil
}

// GetRidership retrieves the ridership data for a specific line ID.
func (c *CsvRidershipDB) GetRidership(lineId string) ([]int64, error) {
	// Create a slice to store the ridership data for each time interval.
	ridership := make([]int64, c.num_intervals)
	
	// Reset the file pointer to the start and reinitialize the CSV reader.
	if err := c.resetFile(); err != nil {
		return nil, err
	}
	
	// Read and skip the header row of the CSV file.
	if _, err := c.csvReader.Read(); err != nil {
		return nil, err
	}

	// Process each record in the CSV file.
	for {
		record, err := c.csvReader.Read()
		if err == io.EOF {
			break // Exit loop when end of file is reached.
		}
		if err != nil {
			return nil, err // Return error if reading fails.
		}
		
		// Extract relevant fields from the record.
		currentLineId := record[0]
		timePeriodId := record[2]
		ridershipCount, err := strconv.ParseInt(record[4], 10, 64)
		if err != nil {
			return nil, err // Return error if parsing fails.
		}
		
		// Check if the current record matches the requested line ID.
		if currentLineId == lineId {
			// Retrieve the index for the time period and update the ridership data.
			if index, exists := c.idIdxMap[timePeriodId]; exists {
				ridership[index] += ridershipCount
			}
		}
	}

	return ridership, nil // Return the compiled ridership data.
}

// resetFile reopens the CSV file and reinitializes the CSV reader.
func (c *CsvRidershipDB) resetFile() error {
	if _, err := c.csvFile.Seek(0, 0); err != nil {
		return err // Return error if seeking fails.
	}
	c.csvReader = csv.NewReader(c.csvFile)
	return nil
}

// Close releases resources associated with the CSV file.
func (c *CsvRidershipDB) Close() error {
	return c.csvFile.Close() // Close the file and return any error encountered.
}
