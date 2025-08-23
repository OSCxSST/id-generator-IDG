package idgenerator

import (
    "errors"
    "sync"
    "time"
)


// ************
// Added bit allocation fields to Settings and IDGenerator.
// Used these fields for masking and packing.
// Provided default values if not set.
// Updated NextID and packing logic to use configurable bits.



// Settings contains configuration for the ID generator.
type Settings struct {
    StartTime        time.Time
    MachineID        func() (uint16, error)
    CheckMachineID   func(uint16) bool
    ElapsedTimeBits  uint8 // Number of bits for elapsed time
    MachineIDBits    uint8 // Number of bits for machine ID
    SequenceBits     uint8 // Number of bits for sequence
}

// Error variables
var (
    ErrStartTimeAhead      = errors.New("start time is ahead of current time")
    ErrNoMachineIDProvided = errors.New("no machine ID provider function")
    ErrInvalidMachineID    = errors.New("invalid machine ID")
)

// IDGenerator represents the generator instance.
type IDGenerator struct {
    mutex           sync.Mutex
    startTime       int64
    elapsedTime     int64
    sequence        uint16
    machineID       uint16
    elapsedTimeBits uint8
    machineIDBits   uint8
    sequenceBits    uint8
    maskSequence    uint16
}

// New creates and initializes an IDGenerator according to the settings.
func New(st Settings) (*IDGenerator, error) {
    now := time.Now().UTC()
    if !st.StartTime.IsZero() && st.StartTime.After(now) {
        return nil, ErrStartTimeAhead
    }
    startTime := st.StartTime
    if startTime.IsZero() {
        startTime = time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC)
    }
    if st.MachineID == nil {
        return nil, ErrNoMachineIDProvided
    }
    mid, err := st.MachineID()
    if err != nil {
        return nil, err
    }
    if st.CheckMachineID != nil && !st.CheckMachineID(mid) {
        return nil, ErrInvalidMachineID
    }
    // Default bits if not set
    if st.ElapsedTimeBits == 0 {
        st.ElapsedTimeBits = 41
    }
    if st.MachineIDBits == 0 {
        st.MachineIDBits = 10
    }
    if st.SequenceBits == 0 {
        st.SequenceBits = 12
    }
    maskSequence := uint16((1 << st.SequenceBits) - 1)
    return &IDGenerator{
        startTime:       toGeneratorTime(startTime),
        elapsedTime:     0,
        sequence:        0,
        machineID:       mid,
        elapsedTimeBits: st.ElapsedTimeBits,
        machineIDBits:   st.MachineIDBits,
        sequenceBits:    st.SequenceBits,
        maskSequence:    maskSequence,
    }, nil
}

// NextID generates the next unique ID. Must be concurrency-safe.
func (g *IDGenerator) NextID() (uint64, error) {
    g.mutex.Lock()
    defer g.mutex.Unlock()

    // Compute current elapsed time units
    currentElapsed := currentElapsedTime(g.startTime)
    if currentElapsed == g.elapsedTime {
        g.sequence = (g.sequence + 1) & g.maskSequence
        if g.sequence == 0 {
            // Sequence wrapped, wait for next time unit
            for currentElapsed <= g.elapsedTime {
                time.Sleep(sleepTime(1))
                currentElapsed = currentElapsedTime(g.startTime)
            }
            g.elapsedTime = currentElapsed
        }
    } else {
        g.sequence = 0
        g.elapsedTime = currentElapsed
    }
    return g.toID()
}

// toGeneratorTime converts a time.Time into generator units since Unix epoch.
func toGeneratorTime(t time.Time) int64 {
    return t.UnixNano() / int64(10*time.Millisecond)
}

// currentElapsedTime returns elapsed time units since startTime.
func currentElapsedTime(startTime int64) int64 {
    now := time.Now().UTC().UnixNano() / int64(10*time.Millisecond)
    return now - startTime
}

// sleepTime returns the duration to sleep when the generator is ahead of the real current time.
func sleepTime(overtime int64) time.Duration {
    return time.Duration(overtime*10) * time.Millisecond
}

// toID packs internal fields into a uint64 ID, or returns an error.
func (g *IDGenerator) toID() (uint64, error) {
    // Pack: [elapsedTime][machineID][sequence]
    id := (uint64(g.elapsedTime) << (g.machineIDBits + g.sequenceBits)) |
        (uint64(g.machineID) << g.sequenceBits) |
        uint64(g.sequence)
    return id, nil
}