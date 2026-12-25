package domain

// WhisperModel is a model as whisper.cpp names it.
type WhisperModel string

func (WhisperModel) Values() []WhisperModel {
	return []WhisperModel{
		WhisperModelLargeV3Turbo,
		WhisperModelLargeV3,
		WhisperModelMedium,
		WhisperModelSmall,
	}
}
