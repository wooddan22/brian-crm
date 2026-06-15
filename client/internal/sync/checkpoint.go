package sync

import (
	"encoding/json"
	"os"
	"time"
)

type Checkpoint struct {
	SourceSystem    string    `json:"source_system"`
	SourceAccount   string    `json:"source_account"`
	SourceMailbox   string    `json:"source_mailbox"`
	SourceMessageID string    `json:"source_message_id"`
	SyncedAt        time.Time `json:"synced_at"`
}

type CheckpointStore struct {
	Path string
}

func (s CheckpointStore) Load() ([]Checkpoint, error) {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Checkpoint{}, nil
		}
		return nil, err
	}

	var checkpoints []Checkpoint
	if err := json.Unmarshal(data, &checkpoints); err != nil {
		return nil, err
	}
	return checkpoints, nil
}

func (s CheckpointStore) Save(checkpoints []Checkpoint) error {
	data, err := json.MarshalIndent(checkpoints, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path, data, 0600)
}
