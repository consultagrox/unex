// Audio mono para redes sin ruta directa. Cada bloque dura 160 ms a 8 kHz.
class VoiceFrame extends AudioWorkletProcessor {
  constructor() {
    super();
    this.samples = new Int16Array(1280);
    this.pos = this.phase = this.sum = this.count = this.peak = 0;
  }
  process(inputs) {
    const channel = inputs[0][0];
    if (!channel) return true;
    for (const sample of channel) {
      this.sum += sample;
      this.count++;
      this.phase += 8000;
      if (this.phase < sampleRate) continue;
      this.phase -= sampleRate;
      const x = Math.max(-1, Math.min(1, this.sum / this.count));
      this.count = this.sum = 0;
      this.samples[this.pos++] = Math.round(x * 32767);
      this.peak = Math.max(this.peak, Math.abs(x));
      if (this.pos === this.samples.length) {
        if (this.peak > .002) this.port.postMessage(this.samples.buffer);
        this.pos = this.peak = 0;
      }
    }
    return true;
  }
}
registerProcessor('voice-frame', VoiceFrame);
