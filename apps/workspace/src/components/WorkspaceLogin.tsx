import wblLogo from '../../../../packages/design-tokens/images/wbl-logo.png';
import {useState, type FormEventHandler} from 'react';
import {ArrowRight, Eye, EyeOff} from 'lucide-react';
import {Fade} from '@animate-ui/react/primitives/effects/fade';
import {useReducedMotion} from 'motion/react';
import {Button} from './coss/button';
import {Input} from './coss/input';
import './workspace-login.css';

type LoginProps = {
  email: string;
  password: string;
  error: string;
  busy: boolean;
  setEmail: (value: string) => void;
  setPassword: (value: string) => void;
  onSubmit: FormEventHandler<HTMLFormElement>;
};

export function WorkspaceLogin({email, password, busy, error, setEmail, setPassword, onSubmit}: LoginProps) {
  const [visible, setVisible] = useState(false);
  const reduced = useReducedMotion();
  return <main className="workspace-entry">
    <header><img src={wblLogo} alt="PT Wulandari Bangun Laksana Tbk"/>
      {import.meta.env.PROD && <a href="/pelaporan/">Portal pelaporan <ArrowRight size={16}/></a>}
    </header>
    <div className="entry-composition">
      <h1>WBL Asset <br/>Intelligence</h1>
      <figure>
        <Fade className="entry-photo" initialOpacity={reduced ? 1 : 0.7} transition={{duration: reduced ? 0 : 0.5}}>
          <img src="/images/pam-tower.jpg" alt="Eksterior PAM Tower di Balikpapan Superblock" fetchPriority="high"/>
        </Fade>
        <figcaption>PAM Tower <span>Balikpapan Superblock</span></figcaption>
      </figure>
      <form onSubmit={onSubmit} aria-busy={busy}>
        <h2>Masuk ke ruang kerja</h2>
        <label htmlFor="workspace-email">Email</label>
        <Input id="workspace-email" nativeInput autoComplete="username" type="email" required value={email} onChange={e => setEmail(e.target.value)}/>
        <label htmlFor="workspace-password">Kata sandi</label>
        <div className="entry-password">
          <Input id="workspace-password" nativeInput type={visible ? 'text' : 'password'} autoComplete="current-password" required value={password} onChange={e => setPassword(e.target.value)}/>
          <Button type="button" size="icon" variant="ghost" aria-label={visible ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'} onClick={() => setVisible(v => !v)}>
            {visible ? <EyeOff size={17}/> : <Eye size={17}/>}
          </Button>
        </div>
        {error && <p className="error" role="alert">{error}</p>}
        <Button type="submit" disabled={busy} loading={busy} className="entry-submit">Masuk <ArrowRight size={16}/></Button>
      </form>
    </div>
  </main>;
}
