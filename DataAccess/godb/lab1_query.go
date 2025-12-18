package godb

import (
	"fmt"
	"os"
)

/*
computeFieldSum should (1) load the csv file named fileName into a heap file
(see [HeapFile.LoadFromCSV]), (2) compute the sum of the integer field named
sumField string and, (3) return its value as an int.

The supplied csv file is comma delimited and has a header.

If the file doesn't exist, can't be opened, the field doesn't exist, or the
field is not an integer, you should return an error.

Note that when you create a HeapFile, you will need to supply a file name;
you can supply a non-existant file, in which case it will be created.
However, subsequent invocations of this method will result in tuples being
reinserted into this file unless you delete (e.g., with [os.Remove] it before
calling NewHeapFile.

Note that you should NOT pass fileName into NewHeapFile -- fileName is a CSV
file that you should call LoadFromCSV on.
*/
func computeFieldSum(bp *BufferPool, fileName string, td TupleDesc, sumField string) (int, error) {
	// TODO: some code goes here
	csvFile, err := os.Open(fileName)
	if err != nil {
		return 0, fmt.Errorf("failed to open file: %v", err)
	}
	defer csvFile.Close()

	// Create a new HeapFile using the provided TupleDesc and BufferPool
	heapFile, err := NewHeapFile("", &td, bp) // Provide an empty file name for the HeapFile
	if err != nil {
		return 0, fmt.Errorf("failed to create HeapFile: %v", err)
	}

	// Load the CSV data into the HeapFile
	err = heapFile.LoadFromCSV(csvFile, true, ",", false)
	if err != nil {
		return 0, fmt.Errorf("failed to load CSV into HeapFile: %v", err)
	}

	// Find the index of the sumField in the TupleDesc
	fieldIndex := -1
	for i, field := range td.Fields {
		if field.Name == sumField {
			if field.Ftype != IntType {
				return 0, fmt.Errorf("field %s is not an integer field", sumField)
			}
			fieldIndex = i
			break
		}
	}
	if fieldIndex == -1 {
		return 0, fmt.Errorf("field %s not found", sumField)
	}

	// Initialize the sum
	sum := 0

	// Create an iterator for the HeapFile
	tid := NewTID() // Create a new transaction ID
	iterator, err := heapFile.Iterator(tid)
	if err != nil {
		return 0, fmt.Errorf("failed to create iterator for HeapFile: %v", err)
	}

	// Iterate through all tuples and sum the integer values of the sumField
	for {
		tuple, err := iterator()
		if err != nil {
			return 0, fmt.Errorf("error while iterating through HeapFile: %v", err)
		}
		if tuple == nil {
			break // No more tuples, end of the iteration
		}

		// Extract the integer value from the field at fieldIndex
		intField, ok := tuple.Fields[fieldIndex].(IntField)
		if !ok {
			return 0, fmt.Errorf("field %s contains a non-integer value", sumField)
		}

		sum += int(intField.Value)
	}

	//Return the computed sum
	return sum, nil
}
