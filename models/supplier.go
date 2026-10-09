
package models

import "time"

type Supplier struct {
    ID        string    `json:"id" db:"id"`
    Name      string    `json:"name" db:"name"`
    Phone     *string   `json:"phone" db:"phone"`
    Email     *string   `json:"email" db:"email"`
    Materials *string   `json:"materials" db:"materials"`
    IsActive  bool      `json:"is_active" db:"is_active"`
    CreatedAt time.Time `json:"created_at" db:"created_at"`
    UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}
