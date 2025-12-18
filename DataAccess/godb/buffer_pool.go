package godb

//BufferPool provides methods to cache pages that have been read from disk.
//It has a fixed capacity to limit the total amount of memory used by GoDB.
//It is also the primary way in which transactions are enforced, by using page
//level locking (you will not need to worry about this until lab3).

import (
	"fmt"
	"sync"
)

// Permissions used to when reading / locking pages
type RWPerm int

const (
	ReadPerm  RWPerm = iota
	WritePerm RWPerm = iota
)

type BufferPool struct {
	// TODO: some code goes here
	numPages   int              // Capacity of the buffer pool
	logFile    *LogFile         // Log file (used in future labs)
	pages      map[pageKey]Page // Map to store cached pages
	pageLock   sync.Mutex       // Mutex for synchronizing access to pages
	dirtyPages map[pageKey]bool // Tracks if a page is dirty (modified)

}

type pageKey struct {
	file   DBFile // The database file
	pageNo int    // Page number
}

// Create a new BufferPool with the specified number of pages
func NewBufferPool(numPages int) (*BufferPool, error) {
	// TODO: some code goes here
	if numPages <= 0 {
		return nil, fmt.Errorf("invalid buffer pool size")
	}
	return &BufferPool{
		numPages:   numPages,
		pages:      make(map[pageKey]Page),
		dirtyPages: make(map[pageKey]bool),
	}, nil
}

// Testing method -- iterate through all pages in the buffer pool
// and flush them using [DBFile.flushPage]. Does not need to be thread/transaction safe.
// Mark pages as not dirty after flushing them.
func (bp *BufferPool) FlushAllPages() {
	// TODO: some code goes here
	bp.pageLock.Lock()
	defer bp.pageLock.Unlock()

	for key, page := range bp.pages {
		if err := bp.flushPage(page); err != nil {
			fmt.Printf("Failed to flush page %v: %v\n", key, err)
		}
		bp.dirtyPages[key] = false // Mark the page as not dirty
	}
}

// flushPage writes the page to disk.
func (bp *BufferPool) flushPage(page Page) error {
	dbFile := page.File() // Assuming the Page has a File method
	return dbFile.WritePage(page)
}

// Abort the transaction, releasing locks. Because GoDB is FORCE/NO STEAL, none
// of the pages tid has dirtied will be on disk so it is sufficient to just
// release locks to abort. You do not need to implement this for lab 1.
func (bp *BufferPool) AbortTransaction(tid TransactionID) {
}

// Commit the transaction, releasing locks. Because GoDB is FORCE/NO STEAL, none
// of the pages tid has dirtied will be on disk, so prior to releasing locks you
// should iterate through pages and write them to disk.  In GoDB lab3 we assume
// that the system will not crash while doing this, allowing us to avoid using a
// WAL. You do not need to implement this for lab 1.
func (bp *BufferPool) CommitTransaction(tid TransactionID) {
}

// Begin a new transaction. You do not need to implement this for lab 1.
//
// Returns an error if the transaction is already running.
func (bp *BufferPool) BeginTransaction(tid TransactionID) error {
	return nil
}

// Retrieve the specified page from the specified DBFile (e.g., a HeapFile), on
// behalf of the specified transaction. If a page is not cached in the buffer pool,
// you can read it from disk uing [DBFile.readPage]. If the buffer pool is full (i.e.,
// already stores numPages pages), a page should be evicted.  Should not evict
// pages that are dirty, as this would violate NO STEAL. If the buffer pool is
// full of dirty pages, you should return an error. Before returning the page,
// attempt to lock it with the specified permission.  If the lock is
// unavailable, should block until the lock is free. If a deadlock occurs, abort
// one of the transactions in the deadlock. For lab 1, you do not need to
// implement locking or deadlock detection. You will likely want to store a list
// of pages in the BufferPool in a map keyed by the [DBFile.pageKey].
func (bp *BufferPool) GetPage(file DBFile, pageNo int, tid TransactionID, perm RWPerm) (Page, error) {
	// TODO: some code goes here
	bp.pageLock.Lock()
	defer bp.pageLock.Unlock()

	key := pageKey{file: file, pageNo: pageNo}

	// Check if the page is already cached in the buffer pool
	if page, ok := bp.pages[key]; ok {
		return page, nil
	}

	// Read the page from disk if not in cache
	page, err := file.ReadPage(pageNo)
	if err != nil {
		return nil, err
	}

	// Evict a page if the buffer pool is full
	if len(bp.pages) >= bp.numPages {
		if err := bp.evictPage(); err != nil {
			return nil, err
		}
	}

	// Cache the page in the buffer pool
	bp.pages[key] = page
	return page, nil
}

// evictPage evicts a page from the buffer pool to make room for a new page.
// It does not evict dirty pages to avoid violating the NO STEAL policy.
func (bp *BufferPool) evictPage() error {
	for key, page := range bp.pages {
		// Check if the page is dirty
		if bp.dirtyPages[key] {
			continue
		}

		// Remove the page from the buffer pool
		delete(bp.pages, key)
		delete(bp.dirtyPages, key)
		return nil
	}
	return fmt.Errorf("all pages are dirty, cannot evict any page")
}
