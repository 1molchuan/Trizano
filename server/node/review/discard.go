package review

// PutBlob stores data in the blob store and gives its SHA-256. A discard backup
// keeps its files there; the sweeper keeps them as long as the backup lives.
func (m *Manager) PutBlob(data []byte) (string, error) {
	return m.blobs.put(data)
}

// Blob reads the blob sha whole.
func (m *Manager) Blob(sha string) ([]byte, error) {
	return m.blobs.get(sha, whole)
}
