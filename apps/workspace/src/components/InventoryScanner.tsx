import {useEffect, useRef, useState} from 'react';
import {Camera} from 'lucide-react';
import {Button} from './coss/button';

export function InventoryScanner({onScan}: {onScan: (number: string) => void}) {
  const video = useRef<HTMLVideoElement>(null);
  const callback = useRef(onScan);
  const [active, setActive] = useState(false);
  const [message, setMessage] = useState('');
  useEffect(() => { callback.current = onScan }, [onScan]);

  useEffect(() => {
    if (!active) return;
    let disposed = false;
    let stream: MediaStream | undefined;
    let timer: number | undefined;
    async function start() {
      try {
        const reader = await import('jsqr');
        if (disposed) return;
        stream = await navigator.mediaDevices.getUserMedia({video: {facingMode: {ideal: 'environment'}}, audio: false});
        const player = video.current;
        if (disposed || !player) {
          stream.getTracks().forEach(track => track.stop());
          return;
        }
        player.srcObject = stream;
        player.scrollIntoView({block:'nearest'});
        await player.play();
        const canvas = document.createElement('canvas');
        const ctx = canvas.getContext('2d', {willReadFrequently: true});
        if (!ctx) throw Error();
        function scan() {
          if (disposed || !player || !ctx) return;
          if (player.readyState >= 2 && player.videoWidth) {
            canvas.width = Math.min(720, player.videoWidth);
            canvas.height = Math.max(1, Math.round(canvas.width * player.videoHeight / player.videoWidth));
            ctx.drawImage(player, 0, 0, canvas.width, canvas.height);
            const frame = ctx.getImageData(0, 0, canvas.width, canvas.height);
            const code = reader.default(frame.data, frame.width, frame.height, {inversionAttempts: 'dontInvert'});
            if (code?.data.startsWith('WBL-ASSET:') && code.data.slice(10).trim()) {
              callback.current(code.data.slice(10).trim());
              setMessage('Nomor inventaris berhasil dipindai.');
              setActive(false);
              return;
            }
            if (code) setMessage('Gunakan label QR inventaris WBL.');
          }
          timer = window.setTimeout(scan, 200);
        }
        scan();
      } catch {
        if (!disposed) {
          setMessage('Kamera tidak tersedia. Masukkan nomor inventaris secara manual.');
          setActive(false);
        }
      }
    }
    void start();
    return () => {
      disposed = true;
      window.clearTimeout(timer);
      stream?.getTracks().forEach(track => track.stop());
    };
  }, [active]);

  return <div className="inventory-scanner">
    <Button type="button" variant="outline" onClick={() => {setMessage(''); setActive(!active)}}><Camera aria-hidden="true"/>{active ? 'Tutup kamera' : 'Pindai QR'}</Button>
    {active && <video ref={video} muted playsInline aria-label="Pratinjau kamera inventaris"/>}
    <span role="status">{message}</span>
  </div>;
}
