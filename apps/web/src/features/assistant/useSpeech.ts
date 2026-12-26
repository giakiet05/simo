import { useCallback, useRef, useState } from 'react'

/** The part of the browser's speech recognition used here. Not in the DOM types yet. */
interface Recognition {
  lang: string
  interimResults: boolean
  onresult: (event: { results: ArrayLike<ArrayLike<{ transcript: string }>> }) => void
  onerror: (event: { error: string }) => void
  onend: () => void
  start: () => void
  stop: () => void
}

type Constructor = new () => Recognition

const browser = window as unknown as { SpeechRecognition?: Constructor; webkitSpeechRecognition?: Constructor }
const Speech = browser.SpeechRecognition ?? browser.webkitSpeechRecognition

/** Turns speech into text on the device's browser. supported is false where that is impossible. */
export function useSpeech(language: 'vi' | 'en', onText: (text: string) => void, onProblem: (denied: boolean) => void) {
  const [listening, setListening] = useState(false)
  const current = useRef<Recognition | null>(null)
  const toggle = useCallback(() => {
    if (current.current) return current.current.stop()
    if (!Speech) return
    const recognition = new Speech()
    recognition.lang = language === 'vi' ? 'vi-VN' : 'en-US'
    recognition.interimResults = true
    recognition.onresult = ({ results }) => onText(Array.from(results, (result) => result[0]?.transcript ?? '').join(' '))
    recognition.onerror = ({ error }) => {
      if (error !== 'aborted') onProblem(error === 'not-allowed' || error === 'service-not-allowed')
    }
    recognition.onend = () => {
      current.current = null
      setListening(false)
    }
    current.current = recognition
    setListening(true)
    recognition.start()
  }, [language, onText, onProblem])
  return { supported: Speech !== undefined, listening, toggle }
}
