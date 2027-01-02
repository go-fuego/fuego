package models

import (
	"context"
	"errors"
	"time"

	"github.com/go-fuego/fuego"
)

// Example of generic response
type BareSuccessResponse[Res any] struct {
	StatusCode int    `json:"statusCode"`
	Result     Res    `json:"result"`
	Message    string `json:"message"`
}

type Pets struct {
	Traits

	ID         string     `json:"id" validate:"required" example:"pet-123456"`
	Name       string     `json:"name" validate:"required" example:"Napoleon"`
	Age        int        `json:"age" example:"2" description:"Age of the pet, in years"`
	IsAdopted  bool       `json:"is_adopted" description:"Is the pet adopted"`
	References References `json:"references"`
	BirthDate  time.Time  `json:"birth_date"`
	FavTreats  []Treat    `json:"treats,omitempty" validate:"dive"`

	Weight    float64        `json:"weight,omitempty" example:"4.5" description:"Weight of the pet, in kilograms"`
	Nicknames []string       `json:"nicknames,omitempty" description:"Other names the pet listens to"`
	Toys      map[string]int `json:"toys,omitempty" description:"Number of toys of each kind"`
}

type Traits struct {
	Breed string `json:"breed" example:"Golden Retriever"`
	Size  string `json:"size" example:"Small"`
}

type PetsCreate struct {
	Name       string     `json:"name" validate:"required,min=1,max=100" example:"Napoleon"`
	Age        int        `json:"age" validate:"min=0,max=100" example:"2" description:"Age of the pet, in years"`
	IsAdopted  bool       `json:"is_adopted" description:"Is the pet adopted"`
	References References `json:"references"`

	Weight    float64        `json:"weight,omitempty" validate:"omitempty,gte=0.1,lte=150" example:"4.5" description:"Weight of the pet, in kilograms"`
	Nicknames []string       `json:"nicknames,omitempty" validate:"omitempty,min=1,max=5,dive,min=2,max=20" description:"Other names the pet listens to"`
	Toys      map[string]int `json:"toys,omitempty" validate:"max=10,dive,keys,max=20,endkeys,min=1" description:"Number of toys of each kind"`
}

type PetsUpdate struct {
	Name       string     `json:"name,omitempty" validate:"min=1,max=100" example:"Napoleon" description:"Name of the pet"`
	Age        int        `json:"age,omitempty" validate:"max=100" example:"2"`
	IsAdopted  *bool      `json:"is_adopted,omitempty" description:"Is the pet adopted"`
	References References `json:"references"`
	FavTreats  []Treat    `json:"treats,omitempty"`
}

type References struct {
	Type  string `json:"type" example:"pet-123456" description:"type of reference"`
	Value string `json:"value"`
}

type Treat struct {
	Name   string `json:"name" validate:"required" description:"the name of a treat"`
	Brand  string `json:"brand,omitempty" description:"The brand of the treat"`
	ItemID string `json:"itemId" validate:"required,uuid" description:"The unique id of the treat"`
}

var _ fuego.InTransformer = &Pets{}

func (*Pets) InTransform(context.Context) error {
	return errors.New("pets must only be used as output")
}
