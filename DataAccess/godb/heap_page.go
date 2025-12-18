package godb

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync"
)

/* HeapPage implements the Page interface for pages of HeapFiles. We have
provided our interface to HeapPage below for you to fill in, but you are not
required to implement these methods except for the three methods that the Page
interface requires.  You will want to use an interface like what we provide to
implement the methods of [HeapFile] that insert, delete, and iterate through
tuples.

In GoDB all tuples are fixed length, which means that given a TupleDesc it is
possible to figure out how many tuple "slots" fit on a given page.

In addition, all pages are PageSize bytes.  They begin with a header with a 32
bit integer with the number of slots (tuples), and a second 32 bit integer with
the number of used slots.

Each tuple occupies the same number of bytes.  You can use the go function
unsafe.Sizeof() to determine the size in bytes of an object.  So, a GoDB integer
(represented as an int64) requires unsafe.Sizeof(int64(0)) bytes.  For strings,
we encode them as byte arrays of StringLength, so they are size
((int)(unsafe.Sizeof(byte('a')))) * StringLength bytes.  The size in bytes  of a
tuple is just the sum of the size in bytes of its fields.

Once you have figured out how big a record is, you can determine the number of
slots on on the page as:

remPageSize = PageSize - 8 // bytes after header
numSlots = remPageSize / bytesPerTuple //integer division will round down

To serialize a page to a buffer, you can then:

write the number of slots as an int32
write the number of used slots as an int32
write the tuples themselves to the buffer

You will follow the inverse process to read pages from a buffer.

Note that to process deletions you will likely delete tuples at a specific
position (slot) in the heap page.  This means that after a page is read from
disk, tuples should retain the same slot number. Because GoDB will never evict a
dirty page, it's OK if tuples are renumbered when they are written back to disk.

*/

type heapPage struct {
	// TODO: some code goes here
	pageNo   int
	desc     *TupleDesc
	tuples   []Tuple
	header   []bool
	dirty    bool
	dirtyTid TransactionID
	sync.Mutex
}

// Construct a new heap page
func newHeapPage(desc *TupleDesc, pageNo int, f *HeapFile) (*heapPage, error) {
	// TODO: some code goes here
	numSlots := (PageSize - 8) / desc.SizeInBytes()
	return &heapPage{
		pageNo: pageNo,
		desc:   desc,
		tuples: make([]Tuple, numSlots),
		header: make([]bool, numSlots),
		file:   f, // Store the reference to the parent HeapFile
	}, nil
}

// Hint: heapfile/insertTuple needs function there:  func (h *heapPage) getNumEmptySlots() int

func (h *heapPage) getNumSlots() int {
	// TODO: some code goes here
	return len(h.header)
}

// getNumEmptySlots returns the number of empty slots in the page
func (h *heapPage) getNumEmptySlots() int {
	empty := 0
	for _, used := range h.header {
		if !used {
			empty++
		}
	}
	return empty
}

// Insert the tuple into a free slot on the page, or return an error if there are
// no free slots.  Set the tuples rid and return it.
func (h *heapPage) insertTuple(t *Tuple) (recordID, error) {
	// TODO: some code goes here
	for i, used := range h.header {
		if !used {
			h.header[i] = true
			h.tuples[i] = *t
			rid := heapFileRid{PageNo: h.pageNo, SlotNo: i}
			t.Rid = rid
			return rid, nil
		}
	}
	return nil, fmt.Errorf("no empty slots")
}

// Delete the tuple at the specified record ID, or return an error if the ID is
// invalid.
func (h *heapPage) deleteTuple(rid recordID) error {
	// TODO: some code goes here
	r, ok := rid.(heapFileRid)
	if !ok || r.PageNo != h.pageNo {
		return fmt.Errorf("invalid record ID")
	}
	if r.SlotNo < 0 || r.SlotNo >= len(h.header) {
		return fmt.Errorf("invalid slot number")
	}
	h.header[r.SlotNo] = false
	h.tuples[r.SlotNo] = Tuple{}
	return nil
}

// Page method - return whether or not the page is dirty
func (h *heapPage) isDirty() bool {
	// TODO: some code goes here
	return h.dirty
}

// Page method - mark the page as dirty
func (h *heapPage) setDirty(tid TransactionID, dirty bool) {
	// TODO: some code goes here
	h.dirty = dirty
	h.dirtyTid = tid
}

// Page method - return the corresponding HeapFile
// for this page.
func (p *heapPage) getFile() DBFile {
	// TODO: some code goes here
	return h.file
}

// Allocate a new bytes.Buffer and write the heap page to it. Returns an error
// if the write to the the buffer fails. You will likely want to call this from
// your [HeapFile.flushPage] method.  You should write the page header, using
// the binary.Write method in LittleEndian order, followed by the tuples of the
// page, written using the Tuple.writeTo method.
func (h *heapPage) toBuffer() (*bytes.Buffer, error) {
	// TODO: some code goes here
	return nil, fmt.Errorf("heap_page.toBuffer not implemented") //replace me
}

// Read the contents of the HeapPage from the supplied buffer.
func (h *heapPage) initFromBuffer(buf *bytes.Buffer) error {
	// TODO: some code goes here
	buf := new(bytes.Buffer)
	err := binary.Write(buf, binary.LittleEndian, int32(len(h.header)))
	if err != nil {
		return nil, err
	}
	err = binary.Write(buf, binary.LittleEndian, int32(h.getNumEmptySlots()))
	if err != nil {
		return nil, err
	}
	for _, t := range h.tuples {
		err = t.writeTo(buf)
		if err != nil {
			return nil, err
		}
	}
	return buf, nil
}

// Return a function that iterates through the tuples of the heap page.  Be sure
// to set the rid of the tuple to the rid struct of your choosing beforing
// return it. Return nil, nil when the last tuple is reached.
func (p *heapPage) tupleIter() func() (*Tuple, error) {
	// TODO: some code goes here
	index := 0
	return func() (*Tuple, error) {
		for index < len(h.tuples) {
			if h.header[index] {
				t := h.tuples[index]
				t.Rid = heapFileRid{PageNo: h.pageNo, SlotNo: index}
				index++
				return &t, nil
			}
			index++
		}
		return nil, nil
	}
}

func (h *heapPage) initFromBuffer(buf *bytes.Buffer) error {
	var numSlots int32
	err := binary.Read(buf, binary.LittleEndian, &numSlots)
	if err != nil {
		return err
	}
	h.tuples = make([]Tuple, numSlots)
	h.header = make([]bool, numSlots)
	for i := range h.tuples {
		err = h.tuples[i].readFrom(buf)
		if err != nil {
			return err
		}
		h.header[i] = true
	}
	return nil
}
