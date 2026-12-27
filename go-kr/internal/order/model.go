package order

import "time"

type Status string

const (
	StatusNew        Status = "new"
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

type Item struct {
	Name     string `json:"name" example:"Keyboard" binding:"required"`
	Quantity int    `json:"quantity" example:"2" minimum:"1" binding:"required"`
	Price    int64  `json:"price" example:"150000" minimum:"1" binding:"required"`
}

type StatusChange struct {
	Status    Status    `json:"status" binding:"required"`
	ChangedAt time.Time `json:"changed_at"`
}

type Order struct {
	ID         int64     `json:"id"`
	Items      []Item    `json:"items" binding:"required,min=1"`
	TotalPrice int64     `json:"total_price"`
	Status     Status    `json:"status" binding:"required"`
	CreatedAt  time.Time `json:"created_at"`
}

type CreateOrderInput struct {
	Items []Item `json:"items" binding:"required,min=1"`
}

type UpdateStatusInput struct {
	Status Status `json:"status" binding:"required" example:"processing"`
}
