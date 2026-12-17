package services

import (
	"context"

	"appdeck/database"
	"appdeck/ent"
)

type NotebookService struct{}

var notebookServiceInstance *NotebookService

// NewNotebookService returns the singleton notebook service instance
func NewNotebookService() *NotebookService {
	if notebookServiceInstance == nil {
		notebookServiceInstance = &NotebookService{}
	}
	return notebookServiceInstance
}

// GetNote retrieves the notebook content for an admin user.
// Returns "" (not an error) if the user has no note yet.
func (s *NotebookService) GetNote(userID string) (string, error) {
	note, err := database.DB.AdminNotebook.Get(context.Background(), userID)
	if err != nil {
		if ent.IsNotFound(err) {
			return "", nil
		}
		return "", err
	}
	return note.Content, nil
}

// SaveNote creates or updates the notebook content for an admin user,
// returning the saved record (so callers can read back UpdatedAt).
func (s *NotebookService) SaveNote(userID string, content string) (*ent.AdminNotebook, error) {
	ctx := context.Background()
	note, err := database.DB.AdminNotebook.Get(ctx, userID)

	if err != nil {
		if ent.IsNotFound(err) {
			return database.DB.AdminNotebook.Create().
				SetID(userID).
				SetContent(content).
				Save(ctx)
		}
		return nil, err
	}

	return note.Update().SetContent(content).Save(ctx)
}
