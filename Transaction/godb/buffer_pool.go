package godb

//BufferPool provides methods to cache pages that have been read from disk.
//It has a fixed capacity to limit the total amount of memory used by GoDB.
//It is also the primary way in which transactions are enforced, by using page
//level locking (you will not need to worry about this until lab3).

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var DEBUGBUFFERPOOL = false

func DebugBufferPool(format string, a ...any) (int, error) {
	if DEBUGBUFFERPOOL || GLOBALDEBUG {
		return fmt.Println(fmt.Sprintf(format, a...))
	}
	return 0, nil
}

// Permissions used to when reading / locking pages
type RWPerm int

// This implements the LRU cache. The buffer pool will always keep pointers to the first and last items

// next is towards more recent
// prev is towards less recent
// doubly linked list :-)
type CacheItem struct {
	previousItem *CacheItem
	nextItem     *CacheItem
	page         Page
	pageKey      any
}

const (
	ReadPerm  RWPerm = iota
	WritePerm RWPerm = iota
)

// DBType is the type of a tuple field, in GoDB, e.g., IntType or StringType
type EvictionPolicy int

const (
	MRU EvictionPolicy = iota
	LRU EvictionPolicy = iota
)

type LockState int

const (
	NoLock LockState = iota
	ReadLock
	WriteLock
)

type LockRequest struct {
	tid      TransactionID
	pageNo   int
	lockType LockState
}

type BufferPool struct {
	// TODO: some code goes here
	capacity         int
	numPages         int
	cacheHead        *CacheItem
	cacheTail        *CacheItem
	fileMap          map[any]*CacheItem
	evictionPolicy   EvictionPolicy
	getNum           int
	CanFlushWhenFull bool

	lock             sync.Mutex
	lockTable        map[int]map[TransactionID]LockState
	waitingList      map[int][]LockRequest
	transactionLocks map[TransactionID]*sync.Mutex
	transactionPages map[TransactionID][]*CacheItem
}

// Create a new BufferPool with the specified number of pages
func NewBufferPool(numPages int) (*BufferPool, error) {
	return &BufferPool{
		capacity:         numPages,
		numPages:         0,
		cacheHead:        nil,
		cacheTail:        nil,
		fileMap:          make(map[any]*CacheItem),
		evictionPolicy:   MRU,
		lockTable:        make(map[int]map[TransactionID]LockState),
		waitingList:      make(map[int][]LockRequest),
		transactionLocks: make(map[TransactionID]*sync.Mutex),
		transactionPages: make(map[TransactionID][]*CacheItem),
	}, nil
}

func (bp *BufferPool) checkRep() error {

	if bp.numPages > bp.capacity ||
		bp.numPages < 0 ||
		(bp.cacheHead == nil && bp.cacheTail != nil) ||
		(bp.cacheTail == nil && bp.cacheHead != nil) ||
		(bp.numPages == 1 && (bp.cacheHead != bp.cacheTail || bp.cacheHead == nil)) ||
		(bp.numPages > 1 && (bp.cacheHead == bp.cacheTail)) ||
		(bp.numPages == 0 && (bp.cacheHead != nil || bp.cacheTail != nil)) ||
		(bp.numPages != 0 && (bp.cacheHead == nil || bp.cacheTail == nil)) ||
		(bp.numPages != len(bp.fileMap)) {
		DebugBufferPool("Throwing ERRS %v %v %v %v %v %v %v %v %v %v %v",
			bp.numPages > bp.capacity,
			bp.numPages < 0,
			(bp.cacheHead == nil && bp.cacheTail != nil),
			(bp.cacheTail == nil && bp.cacheHead != nil),
			(bp.numPages == 1 && (bp.cacheHead != bp.cacheTail || bp.cacheHead == nil)),
			(bp.numPages > 1 && (bp.cacheHead == bp.cacheTail)),
			(bp.numPages == 0 && (bp.cacheHead != nil || bp.cacheTail != nil)),
			(bp.numPages != 0 && (bp.cacheHead == nil || bp.cacheTail == nil)),
			(bp.numPages != len(bp.fileMap)), bp.numPages, len(bp.fileMap))
		return GoDBError{RepInvariantViolated, fmt.Sprintf("cache rep invariant violated. Buffer pool %v", *bp)}
	}

	return nil
}

// Testing method -- iterate through all pages in the buffer pool
// and flush them using [DBFile.flushPage]. Does not need to be thread/transaction safe.
// Mark pages as not dirty after flushing them.
func (bp *BufferPool) FlushAllPages() {
	// TODO: some code goes here
	cacheItem := bp.cacheHead
	for cacheItem != nil {
		if cacheItem.page.isDirty() {
			err := cacheItem.page.getFile().flushPage(cacheItem.page)
			if err != nil {
				DebugBufferPool("Error flushing page: %v", err)
			}
			cacheItem.page.setDirty(0, false)
		}
		cacheItem = cacheItem.previousItem
	}
}

// Abort the transaction, releasing locks. Because GoDB is FORCE/NO STEAL, none
// of the pages tid has dirtied will be on disk so it is sufficient to just
// release locks to abort. You do not need to implement this for lab 1.
func (bp *BufferPool) AbortTransaction(tid TransactionID) {
	// TODO: some code goes here
	bp.lock.Lock()
	defer bp.lock.Unlock()

	// Ensure to flush dirty pages before aborting or committing
	if pages, exists := bp.transactionPages[tid]; exists {
		for _, pageItem := range pages {
			// Make sure to flush dirty pages to disk
			if pageItem.page.isDirty() {
				err := pageItem.page.getFile().flushPage(pageItem.page)
				if err != nil {
					DebugBufferPool("Error flushing page during abort: %v", err)
				}
			}

			// Remove page from cache
			delete(bp.fileMap, pageItem.pageKey)
			bp.numPages--
			// Remove from linked list
			if pageItem.previousItem != nil {
				pageItem.previousItem.nextItem = pageItem.nextItem
			}
			if pageItem.nextItem != nil {
				pageItem.nextItem.previousItem = pageItem.previousItem
			}
		}
	}

	// Cleanup transaction state
	delete(bp.transactionPages, tid)
	delete(bp.transactionLocks, tid)
}

// Commit the transaction, releasing locks. Because GoDB is FORCE/NO STEAL, none
// of the pages tid has dirtied will be on disk, so prior to releasing locks you
// should iterate through pages and write them to disk.  In GoDB lab3 we assume
// that the system will not crash while doing this, allowing us to avoid using a
// WAL. You do not need to implement this for lab 1.
func (bp *BufferPool) CommitTransaction(tid TransactionID) {
	// TODO: some code goes here
	bp.lock.Lock()
	defer bp.lock.Unlock()

	if lock, exists := bp.transactionLocks[tid]; exists {
		lock.Lock()
		defer lock.Unlock()

		if pages, ok := bp.transactionPages[tid]; ok {
			for _, pageItem := range pages {
				delete(bp.fileMap, pageItem.pageKey)
				if pageItem == bp.cacheHead {
					bp.cacheHead = pageItem.nextItem
				}
				if pageItem == bp.cacheTail {
					bp.cacheTail = pageItem.previousItem
				}
				if pageItem.previousItem != nil {
					pageItem.previousItem.nextItem = pageItem.nextItem
				}
				if pageItem.nextItem != nil {
					pageItem.nextItem.previousItem = pageItem.previousItem
				}
				bp.numPages--
			}
		}
		delete(bp.transactionPages, tid)
		delete(bp.transactionLocks, tid)
	}
}

// Begin a new transaction. You do not need to implement this for lab 1.
//
// Returns an error if the transaction is already running.
func (bp *BufferPool) BeginTransaction(tid TransactionID) error {
	// TODO: some code goes here
	bp.lock.Lock()
	defer bp.lock.Unlock()

	if _, exists := bp.transactionLocks[tid]; exists {
		return fmt.Errorf("transaction %v is already running", tid)
	}

	bp.transactionLocks[tid] = &sync.Mutex{}
	bp.transactionPages[tid] = []*CacheItem{}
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
	bp.getNum += 1
	DebugBufferPool("get num is %v\n", bp.getNum)
	// TODO Some code goes here

	// Big beefy method, but is readable imo and would be more confusing to break it up, at least for me

	// try to catch errors proactively
	bp.lock.Lock()
	defer bp.lock.Unlock()

	pageKey := file.pageKey(pageNo)
	cacheItem, ok := bp.fileMap[pageKey]

	// Cache hit
	if ok {
		if bp.cacheHead == cacheItem {
			return cacheItem.page, bp.checkRep()
		}
		if cacheItem.previousItem != nil {
			cacheItem.previousItem.nextItem = cacheItem.nextItem
		}
		if cacheItem.nextItem != nil {
			cacheItem.nextItem.previousItem = cacheItem.previousItem
		}
		cacheItem.previousItem = bp.cacheHead
		cacheItem.nextItem = bp.cacheHead.nextItem
		if bp.cacheHead.nextItem != nil {
			bp.cacheHead.nextItem.previousItem = cacheItem
		}
		bp.cacheHead.nextItem = cacheItem
		bp.cacheHead = cacheItem
		return cacheItem.page, bp.checkRep()
	}

	// Cache miss
	page, err := file.readPage(pageNo)
	if err != nil {
		return nil, err
	}

	return bp.AddPage(page, file, pageNo, tid, perm)
}

// Add page to we don't have to flush immediately when new page created
func (bp *BufferPool) AddPage(page Page, file DBFile, pageNo int, tid TransactionID, perm RWPerm) (Page, error) {
	// Check if buffer pool is full
	if bp.numPages == bp.capacity {
		if _, err := bp.evictPage(); err != nil {
			return nil, err
		}
	}

	pageKey := file.pageKey(pageNo)
	cacheItem := &CacheItem{
		page:    page,
		pageKey: pageKey,
	}

	// Add to head of linked list
	if bp.cacheHead == nil {
		bp.cacheHead = cacheItem
		bp.cacheTail = cacheItem
	} else {
		cacheItem.nextItem = bp.cacheHead
		bp.cacheHead.previousItem = cacheItem
		bp.cacheHead = cacheItem
	}

	bp.fileMap[pageKey] = cacheItem
	bp.numPages++
	return page, nil
}

// AcquireLock tries to acquire a lock for a given transaction on a page.
func (bp *BufferPool) AcquireLock(tid TransactionID, pageNo int, lockType LockState) error {
	bp.lock.Lock()
	defer bp.lock.Unlock()

	// Resolve conflicts or wait for lock availability
	for {
		if err := bp.checkLockCompatibility(pageNo, tid, lockType); err == nil {
			bp.lockTable[pageNo][tid] = lockType
			return nil
		}

		// Wait for lock to be available
		time.Sleep(100 * time.Millisecond)
	}
}

// checkLockCompatibility checks if a transaction can acquire the requested lock type on a page.
func (bp *BufferPool) checkLockCompatibility(pageNo int, tid TransactionID, lockType LockState) error {
	// For read locks, multiple read locks can coexist
	if lockType == ReadLock {
		for otherTid, otherLockType := range bp.lockTable[pageNo] {
			if otherTid != tid && otherLockType == WriteLock {
				return errors.New("write lock already held by another transaction")
			}
		}
		return nil
	}

	// For write locks, no other locks (read or write) can be held by any transaction
	if lockType == WriteLock {
		for otherTid := range bp.lockTable[pageNo] {
			if otherTid != tid {
				return errors.New("write lock cannot be acquired, another transaction holds a lock")
			}
		}
		return nil
	}

	return nil
}

// detectDeadlock checks if there is a circular dependency (deadlock) in the waiting list for a page.
func (bp *BufferPool) detectDeadlock(pageNo int) bool {
	// Simplified deadlock detection using DFS for circular dependencies
	visited := make(map[TransactionID]bool)
	stack := make(map[TransactionID]bool)

	var dfs func(tid TransactionID) bool
	dfs = func(tid TransactionID) bool {
		// Mark the transaction as visited and part of the current stack
		visited[tid] = true
		stack[tid] = true

		// Check all other transactions waiting for the same page
		for _, request := range bp.waitingList[pageNo] {
			if request.tid != tid {
				if !visited[request.tid] {
					if dfs(request.tid) {
						return true
					}
				} else if stack[request.tid] {
					// A cycle is detected
					return true
				}
			}
		}

		// Remove from current stack
		stack[tid] = false
		return false
	}

	// Start DFS from each transaction waiting for this page
	for _, request := range bp.waitingList[pageNo] {
		if !visited[request.tid] && dfs(request.tid) {
			return true // Deadlock detected
		}
	}
	return false
}

// ReleaseLock releases the lock held by the given transaction on a page.
func (bp *BufferPool) ReleaseLock(tid TransactionID, pageNo int) {
	bp.lock.Lock()
	defer bp.lock.Unlock()

	if locks, exists := bp.lockTable[pageNo]; exists {
		delete(locks, tid)
	}

	// After releasing, check if any waiting transaction can now acquire a lock
	bp.resolveWaitingTransactions(pageNo)
}

// resolveWaitingTransactions checks the waiting list and grants locks if conditions are met.
func (bp *BufferPool) resolveWaitingTransactions(pageNo int) {
	for _, request := range bp.waitingList[pageNo] {
		if err := bp.checkLockCompatibility(pageNo, request.tid, request.lockType); err == nil {
			// Grant the lock and remove the request from the waiting list
			bp.lockTable[pageNo][request.tid] = request.lockType
			bp.waitingList[pageNo] = removeRequestFromList(bp.waitingList[pageNo], request)
		}
	}
}

// removeRequestFromList removes the specified request from the list.
func removeRequestFromList(requests []LockRequest, target LockRequest) []LockRequest {
	var result []LockRequest
	for _, req := range requests {
		if req != target {
			result = append(result, req)
		}
	}
	return result
}

// EvictPage removes a page from the buffer pool according to the eviction policy
func (bp *BufferPool) evictPage() (*CacheItem, error) {
	var pageToEvict *CacheItem
	switch bp.evictionPolicy {
	case MRU:
		pageToEvict = bp.cacheTail // Most recently used: evict the tail
	case LRU:
		pageToEvict = bp.cacheHead // Least recently used: evict the head
	default:
		return nil, errors.New("unknown eviction policy")
	}

	if pageToEvict == nil {
		return nil, errors.New("no page to evict")
	}

	// Ensure the page is not dirty
	if pageToEvict.page.isDirty() {
		return nil, errors.New("cannot evict dirty page")
	}

	// Update pointers to remove the page from the list
	if pageToEvict.previousItem != nil {
		pageToEvict.previousItem.nextItem = pageToEvict.nextItem
	}
	if pageToEvict.nextItem != nil {
		pageToEvict.nextItem.previousItem = pageToEvict.previousItem
	}

	// Update head and tail if needed
	if pageToEvict == bp.cacheHead {
		bp.cacheHead = pageToEvict.nextItem
	}
	if pageToEvict == bp.cacheTail {
		bp.cacheTail = pageToEvict.previousItem
	}

	// Remove the page from the file map and decrement page count
	delete(bp.fileMap, pageToEvict.pageKey)
	bp.numPages--

	return pageToEvict, nil
}
