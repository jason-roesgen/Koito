// Short original tones, generated on demand with no recorded audio assets.
export function wrappedDemoAudio(id: number) {
  const rate = 16000, samples = rate * 8;
  const wave = Buffer.alloc(44 + samples * 2);
  wave.write("RIFF", 0);
  wave.writeUInt32LE(wave.length - 8, 4);
  wave.write("WAVEfmt ", 8);
  wave.writeUInt32LE(16, 16);
  wave.writeUInt16LE(1, 20);
  wave.writeUInt16LE(1, 22);
  wave.writeUInt32LE(rate, 24);
  wave.writeUInt32LE(rate * 2, 28);
  wave.writeUInt16LE(2, 32);
  wave.writeUInt16LE(16, 34);
  wave.write("data", 36);
  wave.writeUInt32LE(samples * 2, 40);
  const root = 110 * 2 ** (id % 12 / 12);
  for (let sample = 0; sample < samples; sample++) {
    const time = sample / rate, pulse = time % 2;
    const envelope = Math.min(1, pulse * 8, (2 - pulse) * 5);
    const third = time < 4 ? 1.25 : 1.2;
    const tone = Math.sin(time * root * Math.PI * 2) + .5 * Math.sin(time * root * third * Math.PI * 2);
    wave.writeInt16LE(Math.round(tone * envelope * 2900), 44 + 2 * sample);
  }
  return wave;
}
