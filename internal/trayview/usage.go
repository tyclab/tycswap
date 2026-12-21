package trayview

type Class int

const (
	ClassWeek Class = iota
	ClassModel
	ClassSession
)

const (
	FiveHourLabel = "5h"
	SevenDayLabel = "7d"
)

func ClassOf(label string) Class {
	switch label {
	case FiveHourLabel:
		return ClassSession
	case SevenDayLabel:
		return ClassWeek
	default:
		return ClassModel
	}
}

func (c Class) Name() string {
	switch c {
	case ClassSession:
		return FiveHourLabel
	case ClassModel:
		return "model"
	default:
		return SevenDayLabel
	}
}
