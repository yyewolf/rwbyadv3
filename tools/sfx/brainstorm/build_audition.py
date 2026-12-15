#!/usr/bin/env python3
"""Throwaway: turn downloaded CC0 packs into one local audition page.

Usage: python3 -I build_audition.py <dl_dir> <out_dir>
<dl_dir>/<category>/<pack>/... holds the raw downloads (zip/7z/loose audio).
Writes <out_dir>/index.html and <out_dir>/a/<id>.mp3 (normalised previews).
"""
import html, json, os, re, subprocess, sys, zipfile, shutil

AUDIO = ('.wav', '.ogg', '.mp3', '.flac', '.aif', '.aiff')
LABELS = {
    'trade': 'Trades — coins, paper, cards',
    'loot': 'Loot boxes — cards, chests, metal rings',
    'dungeon': 'Dungeons — ambience, fire, steps, Grimm',
    'arena': 'Arenas — blades, impacts, crowd',
    'ui': 'Interface — clicks and switches',
}


def extract(pack_dir):
    for f in os.listdir(pack_dir):
        p = os.path.join(pack_dir, f)
        out = os.path.join(pack_dir, '_x', os.path.splitext(f)[0])
        if f.endswith('.zip'):
            os.makedirs(out, exist_ok=True)
            with zipfile.ZipFile(p) as z:
                for m in z.infolist():
                    name = os.path.normpath(m.filename)
                    if name.startswith('..') or os.path.isabs(name) or m.is_dir():
                        continue
                    if not name.lower().endswith(AUDIO):
                        continue
                    dest = os.path.join(out, name)
                    os.makedirs(os.path.dirname(dest), exist_ok=True)
                    with z.open(m) as src, open(dest, 'wb') as dst:
                        shutil.copyfileobj(src, dst)
        elif f.endswith('.7z'):
            os.makedirs(out, exist_ok=True)
            subprocess.run(['bsdtar', '-xf', p, '-C', out], check=False,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def duration(path):
    r = subprocess.run(['ffprobe', '-v', 'error', '-show_entries', 'format=duration',
                        '-of', 'csv=p=0', path], capture_output=True, text=True)
    try:
        return float(r.stdout.strip())
    except ValueError:
        return None


def main(dl, out):
    os.makedirs(os.path.join(out, 'a'), exist_ok=True)
    groups = {}
    n = 0
    for cat in sorted(os.listdir(dl)):
        for pack in sorted(os.listdir(os.path.join(dl, cat))):
            pdir = os.path.join(dl, cat, pack)
            extract(pdir)
            files = []
            for root, _, fs in os.walk(pdir):
                for f in sorted(fs):
                    if f.lower().endswith(AUDIO):
                        files.append(os.path.join(root, f))
            # Prefer one format per sound: drop .mp3/.ogg twins of a .wav.
            seen = {}
            for f in files:
                key = os.path.splitext(os.path.relpath(f, pdir).replace('_x/', ''))[0]
                key = re.sub(r'_0$', '', key)
                if key not in seen or f.endswith('.wav'):
                    seen[key] = f
            for key, f in sorted(seen.items()):
                d = duration(f)
                if d is None or d < 0.03:
                    continue
                sid = f'{cat}-{n:04d}'
                n += 1
                dest = os.path.join(out, 'a', sid + '.mp3')
                # Same loudness for every preview so you judge character, not volume.
                # Long files (ambiences) are cut to 20 s.
                subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', f, '-t', '20',
                                '-af', 'loudnorm=I=-18:TP=-1.5:LRA=11', '-ar', '44100',
                                '-ac', '2', '-b:a', '128k', dest], check=False)
                if not os.path.exists(dest):
                    continue
                name = os.path.basename(key)
                groups.setdefault(cat, {}).setdefault(pack, []).append(
                    {'id': sid, 'name': name, 'dur': round(d, 2)})
    write_page(out, groups)
    print(n, 'sounds')


def write_page(out, groups):
    sections = []
    for cat in ['trade', 'loot', 'dungeon', 'arena', 'ui']:
        if cat not in groups:
            continue
        packs = []
        for pack, items in groups[cat].items():
            rows = ''.join(
                f'<li data-id="{i["id"]}"><button class="play" title="Play">▶</button>'
                f'<span class="nm">{html.escape(i["name"])}</span>'
                f'<span class="du">{i["dur"]:.1f}s</span>'
                f'<span class="v"><button data-v="love">★</button><button data-v="no">✗</button>'
                f'<button data-v="maybe">?</button></span></li>'
                for i in items)
            src = f'https://opengameart.org/content/{pack}'
            packs.append(f'<details><summary><b>{html.escape(pack)}</b> <span class="c">{len(items)} sounds</span> '
                         f'<a href="{src}" target="_blank">source</a> '
                         f'<button class="all">play 5 random</button></summary><ul>{rows}</ul></details>')
        sections.append(f'<section><h2>{LABELS[cat]}</h2>{"".join(packs)}</section>')
    page = TEMPLATE.replace('%SECTIONS%', ''.join(sections))
    with open(os.path.join(out, 'index.html'), 'w') as f:
        f.write(page)


TEMPLATE = """<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">
<title>Sound audition — CC0 packs</title>
<style>
:root{--bg:#1c1029;--panel:#2a1a3d;--ink:#efe6f7;--dim:#a796bb;--torch:#f0a33a;--love:#f0c040;--no:#c0392b}
body{background:radial-gradient(ellipse at top,#392258,var(--bg) 70%) fixed;color:var(--ink);font:15px/1.45 system-ui,sans-serif;margin:0;padding:24px 32px 120px;max-width:980px}
h1{font-weight:600;margin:0 0 4px}p.lead{color:var(--dim);margin:0 0 20px}
h2{margin:28px 0 8px;border-left:4px solid var(--torch);padding-left:10px;font-weight:600}
details{background:var(--panel);border-radius:6px;margin:6px 0;padding:6px 12px}
summary{cursor:pointer;padding:4px 0}summary .c{color:var(--dim);font-size:13px}
a{color:var(--torch);font-size:13px}
ul{list-style:none;margin:6px 0;padding:0;columns:2;column-gap:24px}
li{display:flex;align-items:center;gap:8px;padding:2px 4px;border-radius:4px;break-inside:avoid}
li.playing{background:#3d2757}li.love .nm{color:var(--love)}li.no .nm{color:var(--dim);text-decoration:line-through}li.maybe .nm{font-style:italic}
.nm{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:13px}.du{color:var(--dim);font:12px monospace}
button{background:#3b2652;color:var(--ink);border:1px solid #57407a;border-radius:4px;cursor:pointer;font-size:12px;padding:2px 7px}
button:hover{border-color:var(--torch)}.v button{opacity:.55}li.love [data-v=love],li.no [data-v=no],li.maybe [data-v=maybe]{opacity:1;border-color:var(--torch)}
#bar{position:fixed;left:0;right:0;bottom:0;background:#120a1cee;border-top:1px solid #57407a;padding:10px 32px;display:flex;gap:12px;align-items:center}
#bar textarea{flex:1;height:40px;background:#1c1029;color:var(--ink);border:1px solid #57407a;font:12px monospace}
</style></head><body>
<h1>Sound audition</h1>
<p class="lead">Free CC0 packs, all set to the same loudness so you hear the character, not the volume. Space = stop.
Mark sounds with ★ (love it), ✗ (no) or ? (maybe), add a note at the bottom, then press "Copy for Claude" and paste it into the chat.</p>
%SECTIONS%
<div id="bar"><span id="count">0 marked</span><textarea id="note" placeholder="Overall notes: what you liked, what felt cheap or 'AI'…"></textarea><button id="copy">Copy for Claude</button></div>
<script>
const KEY='rwby.audition.v1';const st=JSON.parse(localStorage.getItem(KEY)||'{"v":{},"note":""}');
let cur=null;
function play(li){if(cur){cur.a.pause();cur.li.classList.remove('playing')}const a=new Audio('a/'+li.dataset.id+'.mp3');a.play();li.classList.add('playing');a.onended=()=>li.classList.remove('playing');cur={a,li}}
function save(){localStorage.setItem(KEY,JSON.stringify(st));document.getElementById('count').textContent=Object.keys(st.v).length+' marked'}
document.querySelectorAll('li').forEach(li=>{const v=st.v[li.dataset.id];if(v)li.classList.add(v.v)});
document.addEventListener('click',e=>{const b=e.target.closest('button');if(!b)return;const li=b.closest('li');
 if(b.classList.contains('play'))play(li);
 else if(b.dataset.v){const v=b.dataset.v;li.classList.remove('love','no','maybe');
  if(st.v[li.dataset.id]?.v===v)delete st.v[li.dataset.id];else{li.classList.add(v);
   const d=li.closest('details');st.v[li.dataset.id]={v,pack:d.querySelector('summary b').textContent,name:li.querySelector('.nm').textContent}}save()}
 else if(b.classList.contains('all')){e.preventDefault();const d=b.closest('details');d.open=true;const lis=[...d.querySelectorAll('li')].sort(()=>Math.random()-.5).slice(0,5);
  lis.forEach((li,i)=>setTimeout(()=>play(li),i*1400))}});
document.addEventListener('keydown',e=>{if(e.code==='Space'&&e.target.tagName!=='TEXTAREA'){e.preventDefault();cur?.a.pause()}});
const note=document.getElementById('note');note.value=st.note;note.oninput=()=>{st.note=note.value;save()};
document.getElementById('copy').onclick=()=>{const by={love:[],maybe:[],no:[]};for(const[id,x]of Object.entries(st.v))by[x.v].push(`${id} ${x.pack}/${x.name}`);
 const t=`AUDITION\\nloved:\\n${by.love.join('\\n')}\\nmaybe:\\n${by.maybe.join('\\n')}\\nrejected:\\n${by.no.join('\\n')}\\nnotes: ${st.note}`;
 const done=()=>document.getElementById('copy').textContent='Copied ✓';const show=()=>{let o=document.getElementById('out');if(!o){o=document.createElement('textarea');o.id='out';o.style.cssText='position:fixed;left:32px;right:32px;bottom:70px;height:40vh;background:#120a1c;color:#efe6f7;font:12px monospace;border:1px solid #f0a33a';document.body.appendChild(o)}o.value=t;o.focus();o.select();try{if(document.execCommand('copy'))done()}catch{}};if(navigator.clipboard&&window.isSecureContext)navigator.clipboard.writeText(t).then(done,show);else show()};
save();
</script></body></html>"""

if __name__ == '__main__':
    main(sys.argv[1], sys.argv[2])
