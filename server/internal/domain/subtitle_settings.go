package domain

// WhisperModel is a Whisper model as whisper.cpp names it, or Parakeet.
type WhisperModel string

func (WhisperModel) Values() []WhisperModel {
	return []WhisperModel{
		WhisperModelLargeV3Turbo,
		WhisperModelLargeV3,
		WhisperModelMedium,
		WhisperModelSmall,
		WhisperModelParakeet,
	}
}
