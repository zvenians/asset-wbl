import {useEffect, useRef, useState, type MouseEvent} from 'react';
import {Files} from 'lucide-react';
import {Button} from './coss/button';
import {Table, TableHeader, TableBody, TableRow, TableHead, TableCell} from './coss/table';
import {DocumentActions} from './DocumentActions';
import {ActionDialog} from './ActionDialog';

export type DocumentRecord = {
  id: string; title: string; category: string; department: string; created_at: string;
  filename: string; mime_type: string; size_bytes: number; version: number;
  uploaded_by: string; first_uploaded_by: string; updated_at: string | null; can_manage?: boolean;
};

type Props = {
  items: DocumentRecord[];
  grid: boolean;
  api: (path: string, options?: RequestInit) => Promise<any>;
  onPreview: (id: string, version?: string) => void;
  chooseFolder: (month: string) => void;
  onChanged: (message?: string) => void;
};

const timeZone = 'Asia/Makassar';
const folderKey = new Intl.DateTimeFormat('sv-SE', {timeZone, year: 'numeric', month: '2-digit'});
const folderName = new Intl.DateTimeFormat('id-ID', {timeZone, month: 'long'});

export function DocumentBrowserResults({items, grid, api, onPreview, chooseFolder, onChanged}: Props) {
  const [ids, setIds] = useState<string[]>([]);
  const [actions, setActions] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [copyStatus, setCopyStatus] = useState('');
  const anchor = useRef<string | null>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const trigger = useRef<HTMLElement | null>(null);
  const selectAll = useRef<HTMLInputElement>(null);
  const selected = items.filter(item => ids.includes(item.id));
  const single = selected.length === 1 ? selected[0] : undefined;
  useEffect(() => {
    if (selectAll.current) selectAll.current.indeterminate = ids.length > 0 && ids.length < items.length;
  }, [ids, items]);
  useEffect(() => { if (actions) closeButton.current?.focus(); }, [actions, ids]);

  function select(next: string[]) {
    setIds(next);
    setActions(false);
    setCopyStatus('');
  }
  function clickItem(event: MouseEvent, id: string, checkbox = false) {
    if (!checkbox && (event.target as Element).closest('button,input,label,a,summary')) return;
    if (event.shiftKey && anchor.current) {
      const start = items.findIndex(item => item.id === anchor.current);
      const end = items.findIndex(item => item.id === id);
      const range = items.slice(Math.min(start, end), Math.max(start, end) + 1).map(item => item.id);
      select(event.ctrlKey || event.metaKey ? [...new Set([...ids, ...range])] : range);
    } else {
      select(checkbox || event.ctrlKey || event.metaKey
        ? ids.includes(id) ? ids.filter(value => value !== id) : [...ids, id]
        : [id]);
      anchor.current = id;
    }
  }
  function openActions(event: MouseEvent<HTMLElement>, id?: string) {
    event.preventDefault();
    trigger.current = event.currentTarget;
    if (id && !ids.includes(id)) { setIds([id]); anchor.current = id; }
    setCopyStatus('');
    setActions(true);
  }
  function closeActions() {
    setActions(false);
    trigger.current?.focus();
  }
  async function archive() {
    const failed: string[] = [];
    for (const item of selected) {
      try {
        await api('/documents/' + item.id + '/metadata', {method: 'PATCH', body: JSON.stringify({archive: true})});
      } catch { failed.push(item.title); }
    }
    onChanged(failed.length ? 'Gagal mengarsipkan: ' + failed.join(', ') : selected.length + ' dokumen diarsipkan.');
  }
  async function copyNames() {
    try {
      await navigator.clipboard.writeText(selected.map(item => item.title).join('\n'));
      setCopyStatus('Nama dokumen disalin.');
    } catch { setCopyStatus('Gagal menyalin nama dokumen.'); }
  }
  function controls(item: DocumentRecord) {
    return <Button variant="outline" onClick={event => openActions(event, item.id)}>Tindakan</Button>;
  }
  function checkbox(item: DocumentRecord) {
    return <input type="checkbox" aria-label={'Pilih ' + item.title} checked={ids.includes(item.id)}
      onClick={event => clickItem(event, item.id, true)} onChange={() => {}}/>;
  }
  function folder(item: DocumentRecord) {
    const date = new Date(item.created_at);
    const month = folderKey.format(date);
    return <button className="archive-folder-link" onClick={() => chooseFolder(month)}>
      Arsip Dokumen / {month.slice(0, 4)} / {folderName.format(date)}
    </button>;
  }
  function itemProps(item: DocumentRecord) {
    return {
      'data-selected': ids.includes(item.id), tabIndex: -1,
      onClick: (event: MouseEvent) => clickItem(event, item.id),
      onContextMenu: (event: MouseEvent<HTMLElement>) => openActions(event, item.id),
    };
  }
  return <>
    <div className="archive-selection">
      <label><input ref={selectAll} type="checkbox" checked={ids.length === items.length}
        onChange={event => { anchor.current = null; select(event.target.checked ? items.map(item => item.id) : []); }}/>
        Pilih semua di halaman ini</label>
      {!!ids.length && <><span role="status">{ids.length} dipilih</span>
        <Button variant="outline" onClick={event => openActions(event)}>Tindakan pilihan</Button></>}
    </div>
    {actions && <section className="archive-context" aria-label="Tindakan dokumen"
      onKeyDown={event => { if (event.key === 'Escape' && !event.defaultPrevented && !confirm) closeActions(); }}>
      <strong>{single?.title ?? selected.length + ' dokumen dipilih'}</strong>
      <button ref={closeButton} onClick={closeActions}>Tutup tindakan</button>
      <Button variant="outline" onClick={copyNames}>Salin nama dokumen</Button>
      {copyStatus && <span role="status">{copyStatus}</span>}
      {single ? <>
        <Button variant="outline" disabled={!single.version} onClick={() => onPreview(single.id)}>Pratinjau</Button>
        <DocumentActions key={single.id} record={single} api={api} onChanged={() => onChanged()} onPreview={onPreview}/>
      </> : selected.every(item => item.can_manage) &&
        <Button variant="destructive-outline" onClick={() => setConfirm(true)}>Arsipkan pilihan</Button>}
    </section>}
    <ActionDialog config={confirm ? {title: 'Arsipkan ' + selected.length + ' dokumen?', description: 'Dokumen akan disembunyikan dari arsip aktif. Riwayat versi tetap tersedia.', confirm: 'Arsipkan', destructive: true, onSubmit: archive} : null} onClose={() => setConfirm(false)}/>
    {grid ? <div className="archive-grid">{items.map(item =>
      <article key={item.id} {...itemProps(item)}>
        {checkbox(item)} <Files size={25}/><h3>{item.title}</h3>
        <p>{item.department || 'Departemen belum tercatat'} · versi {item.version}</p>
        <p>Diunggah oleh {item.uploaded_by}</p>{folder(item)}{controls(item)}
      </article>)}</div> :
      <div className="archive-table"><Table><TableHeader><TableRow>
        {['Pilih', 'Dokumen', 'Departemen', 'Upload', 'Folder', 'Ukuran / versi', 'File'].map(name => <TableHead key={name}>{name}</TableHead>)}
      </TableRow></TableHeader><TableBody>{items.map(item =>
        <TableRow key={item.id} {...itemProps(item)}>
          <TableCell>{checkbox(item)}</TableCell>
          <TableCell><strong>{item.title}</strong><small>{item.category.replaceAll('_', ' ')} · {item.filename || 'Belum ada file'}</small></TableCell>
          <TableCell>{item.department || 'Belum tercatat'}</TableCell>
          <TableCell>{new Date(item.created_at).toLocaleDateString('id-ID', {timeZone})}
            <small>Unggahan awal: {item.first_uploaded_by}</small><small>Versi terbaru: {item.uploaded_by}</small></TableCell>
          <TableCell>{folder(item)}</TableCell>
          <TableCell>{(item.size_bytes / 1024).toLocaleString('id-ID', {maximumFractionDigits: 0})} KB<small>Versi {item.version}</small></TableCell>
          <TableCell>{controls(item)}</TableCell>
        </TableRow>)}</TableBody></Table></div>}
  </>;
}
