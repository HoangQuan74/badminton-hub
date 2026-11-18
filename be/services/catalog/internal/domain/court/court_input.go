package court

type CreateCourtInput struct {
	Name                string `validate:"required"`
	SlotIntervalMinutes int32
}

type UpdateCourtInput struct {
	Name                string `validate:"required"`
	SlotIntervalMinutes int32
	Status              string
}
