
package main

import (
	"fmt"
	"sync"
	"time"
)

// The default start epoch for the ID generator, based on the problem description.
var defaultEpoch = time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC)

// Define custom error types for clear error handling.
var (
	ErrStartTimeAhead      = fmt.Errorf("start time cannot be in the future")
	ErrNoMachineIDProvided = fmt.Errorf("machine ID function is not provided")
	ErrInvalidMachineID    = fmt.Errorf("invalid machine ID")
)

// Settings contains configuration for the ID generator.
type Settings struct {
	StartTime      time.Time
	MachineID      func() (uint16, error)
	CheckMachineID func(uint16) bool
}

// IDGenerator represents the generator instance.
// The mutex protects the shared state from concurrent access.
type IDGenerator struct {
	mu          sync.Mutex
	startTime   int64
	elapsedTime int64
	sequence    uint16
	machineID   uint16
}

// Bit allocation constants for the 64-bit ID.
// This design allows for a clear bit-packing structure.
const (
	elapsedTimeBits = 39
	machineIDBits   = 10
	sequenceBits    = 14

	// Pre-calculated bit masks and maximum values.
	maxElapsedTime = int64((1 << elapsedTimeBits) - 1)
	maxMachineID   = uint16((1 << machineIDBits) - 1)
	maxSequence    = uint16((1 << sequenceBits) - 1)

	// Shift positions for packing the ID.
	elapsedTimeShift = uint64(machineIDBits + sequenceBits)
	machineIDShift   = uint64(sequenceBits)
)

// New creates and initializes an IDGenerator according to the settings.
func New(st Settings) (*IDGenerator, error) {
	// 1. Validate StartTime. If StartTime.IsZero(), set the default epoch.
	startTime := st.StartTime
	if startTime.IsZero() {
		startTime = defaultEpoch
	}

	// 2. Ensure the start time is not in the future.
	if startTime.After(time.Now()) {
		return nil, ErrStartTimeAhead
	}

	// 3. Validate that st.MachineID is not nil.
	if st.MachineID == nil {
		return nil, ErrNoMachineIDProvided
	}

	// 4. Call st.MachineID() and handle any error.
	machineID, err := st.MachineID()
	if err != nil {
		return nil, err
	}

	// 5. If st.CheckMachineID is provided, call it to validate the machine ID.
	if st.CheckMachineID != nil && !st.CheckMachineID(machineID) {
		return nil, ErrInvalidMachineID
	}

	// 6. Initialize and return *IDGenerator with proper starting values.
	// The startTime is converted to generator units to avoid repeated calculations.
	g := &IDGenerator{
		startTime: toGeneratorTime(startTime),
		machineID: machineID,
	}

	return g, nil
}

// NextID generates the next unique ID. Must be concurrency-safe.
func (g *IDGenerator) NextID() (uint64, error) {
	// Use a mutex to lock the critical section and ensure concurrency safety.
	g.mu.Lock()
	defer g.mu.Unlock()

	// A loop to handle sequence overflow by waiting for the next time unit.
	for {
		now := currentElapsedTime(g.startTime)

		// This handles the rare but important case of the system clock moving backwards.
		if now < g.elapsedTime {
			return 0, fmt.Errorf("clock moved backwards")
		}

		if now == g.elapsedTime {
			// We are in the same time unit, so we increment the sequence.
			g.sequence++
			// If the sequence overflows, we must wait for the next time unit.
			if g.sequence > maxSequence {
				// The loop will continue, effectively waiting for `now` to be greater than `g.elapsedTime`.
				continue
			}
		} else {
			// Time has advanced, so we reset the sequence and update the elapsed time.
			g.elapsedTime = now
			g.sequence = 0
		}

		// Exit the loop once a valid ID can be generated without waiting.
		break
	}

	// Call the helper to pack the fields into a 64-bit ID.
	return g.toID()
}

// toGeneratorTime converts a time.Time into generator units (10ms).
func toGeneratorTime(t time.Time) int64 {
	return t.UnixNano() / int64(time.Millisecond*10)
}

// currentElapsedTime returns elapsed time units since startTime.
func currentElapsedTime(startTime int64) int64 {
	return toGeneratorTime(time.Now()) - startTime
}

// sleepTime returns the duration to sleep when the generator is ahead of the real current time.
// This function calculates how long to sleep (in nanoseconds) so that the
// internal `elapsedTime` will align with the real time unit boundary.
func sleepTime(overtime int64) time.Duration {
	return time.Duration(overtime) * time.Millisecond * 10
}

// toID packs internal fields into a uint64 ID, or returns an error.
func (g *IDGenerator) toID() (uint64, error) {
	// First, check for overflows to ensure the generated ID will not be corrupted.
	if g.elapsedTime > maxElapsedTime {
		return 0, fmt.Errorf("elapsed time exceeds max bit length")
	}
	if g.sequence > maxSequence {
		return 0, fmt.Errorf("sequence exceeds max bit length")
	}
	if g.machineID > maxMachineID {
		return 0, ErrInvalidMachineID
	}

	var id uint64
	id |= uint64(g.elapsedTime) << elapsedTimeShift
	id |= uint64(g.machineID) << machineIDShift
	id |= uint64(g.sequence)

	return id, nil
}


// ...existing code...

func main() {
    settings := Settings{
        StartTime: time.Time{}, // Use default epoch
        MachineID: func() (uint16, error) { return 1, nil },
    }
    gen, err := New(settings)
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    id, err := gen.NextID()
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    fmt.Println("Generated ID:", id)
}