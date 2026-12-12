package match

// Input limits in simulation commands. The transport also checks the batch
// limit before allocating a slice from an untrusted count.
const (
	MaxInputBatch = 16
	maxQueue      = 60
)
