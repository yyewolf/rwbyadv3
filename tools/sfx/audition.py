"""Build and serve the audition page for the staged sounds.

  SFX_BIND=100.79.30.125:8765 python3 -I tools/sfx/audition.py

The owner marks each sound ★ / ✗ / ?, then "Copy for Claude" exports the marks and a
ready approved.json. Only ★ sounds ship.
"""
import html
import json
import os
import sys
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(__file__))
from render import stage_dir  # noqa: E402

GROUPS = [('boxes', 'Pack opening'), ('ui', 'Interface and duel'), ('combat', 'Combat: dungeon, arena, duel'),
          ('dungeon', 'Dungeon only'), ('music', 'Background music')]


def build():
    base = stage_dir()
    meta = json.load(open(os.path.join(base, 'meta.json')))
    approved_path = os.path.join(os.path.dirname(__file__), 'approved.json')
    approved = json.load(open(approved_path)) if os.path.exists(approved_path) else {}
    sections = []
    for g, label in GROUPS:
        rows = []
        for m in (m for m in meta if m['group'] == g):
            vs = ''.join(f'<button class="p" data-f="{html.escape(f)}">{i + 1}</button>' for i, f in enumerate(m['files']))
            lufs = ' '.join(f'{l:g}' for l in m['lufs'])
            mine = ' mine' if 'MY CALL' in m['note'] else ''
            ok = ' shipped' if approved.get(m['id']) else ''
            rows.append(
                f'<li data-id="{m["id"]}" class="{mine}{ok}"><span class="nm">{m["id"]}</span>'
                f'<span class="vs">{vs}<button class="all">all</button></span>'
                f'<span class="note">{html.escape(m["note"])}</span>'
                f'<span class="lu" title="loudness of each variant (target {m["target"]} LUFS)">{lufs}</span>'
                f'<span class="v"><button data-v="love">★</button><button data-v="no">✗</button>'
                f'<button data-v="maybe">?</button></span></li>')
        sections.append(f'<section><h2>{label}</h2><ul>{"".join(rows)}</ul></section>')
    page = TEMPLATE.replace('%SECTIONS%', ''.join(sections))
    with open(os.path.join(base, 'index.html'), 'w') as f:
        f.write(page)


TEMPLATE = """<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">
<title>Game sound audition</title>
<style>
:root{--bg:#1c1029;--panel:#2a1a3d;--ink:#efe6f7;--dim:#a796bb;--torch:#f0a33a;--love:#f0c040}
body{background:radial-gradient(ellipse at top,#392258,var(--bg) 70%) fixed;color:var(--ink);font:15px/1.45 system-ui,sans-serif;margin:0;padding:24px 32px 140px;max-width:1100px}
h1{font-weight:600;margin:0 0 4px}p.lead{color:var(--dim);margin:0 0 14px;max-width:80ch}
h2{margin:26px 0 8px;border-left:4px solid var(--torch);padding-left:10px;font-weight:600}
ul{list-style:none;margin:0;padding:0}
li{display:grid;grid-template-columns:130px auto 1fr 150px auto;gap:10px;align-items:center;background:var(--panel);border-radius:6px;margin:4px 0;padding:6px 10px}
li.playing{outline:1px solid var(--torch)}li.mine .nm::after{content:' (my call)';color:var(--torch);font-size:11px}
li.shipped .nm::before{content:'✓ ';color:#6c6}
li.love .nm{color:var(--love)}li.no .nm{color:var(--dim);text-decoration:line-through}li.maybe .nm{font-style:italic}
.nm{font:13px monospace}.note{color:var(--dim);font-size:13px}.lu{color:var(--dim);font:11px monospace}
button{background:#3b2652;color:var(--ink);border:1px solid #57407a;border-radius:4px;cursor:pointer;font-size:12px;padding:2px 8px;margin-right:2px}
button:hover{border-color:var(--torch)}.v button{opacity:.55}li.love [data-v=love],li.no [data-v=no],li.maybe [data-v=maybe]{opacity:1;border-color:var(--torch)}
.demo{background:var(--panel);border-radius:6px;padding:10px 12px;margin:8px 0}.demo b{margin-right:10px}
#bar{position:fixed;left:0;right:0;bottom:0;background:#120a1cee;border-top:1px solid #57407a;padding:10px 32px;display:flex;gap:12px;align-items:center}
#bar textarea{flex:1;height:44px;background:#1c1029;color:var(--ink);border:1px solid #57407a;font:12px monospace}
</style></head><body>
<h1>Game sound audition</h1>
<p class="lead">Every sound the game would ship, at its real in-game loudness. Each has several variants (1, 2, 3…): the game
picks one at random, never the same twice in a row, with a slight change in pitch and volume each time. Mark each sound
★ (ship it), ✗ (no) or ? (unsure: say why in the notes), then press "Copy for Claude" and paste it into the chat.
Space stops everything.</p>
<div class="demo"><b>Pack opening as the game plays it:</b>
<button data-demo="0">Common</button><button data-demo="2">Rare</button><button data-demo="3">Very Rare</button>
<button data-demo="4">Legendary</button><button data-demo="5">Collector</button>
<button data-batch="1">Batch of 8</button>
<span class="note">pack tears at 0 s, card lands at 1.4 s with the jingle, the rarity accent on its last chord</span></div>
%SECTIONS%
<div id="bar"><span id="count">0 marked</span><textarea id="note" placeholder="Notes: what felt cheap, too loud, too quiet, too 'AI'; your Ambrosius idea…"></textarea><button id="copy">Copy for Claude</button></div>
<script>
const KEY='rwby.sfx-audition.v1';const st=JSON.parse(localStorage.getItem(KEY)||'{"v":{},"note":""}');
let live=[];
function stopAll(){live.forEach(a=>{a.pause()});live=[];document.querySelectorAll('.playing').forEach(l=>l.classList.remove('playing'))}
function snd(f,at=0,li=null){const t=setTimeout(()=>{const a=new Audio(f);const music=f.startsWith('music/');if(music)a.loop=true;else{a.playbackRate=1+(Math.random()*2-1)*.03;a.preservesPitch=false}a.play();live.push(a);
 if(li){li.classList.add('playing');a.onended=()=>li.classList.remove('playing')}},at);live.push({pause:()=>clearTimeout(t)})}
function files(id){return [...document.querySelectorAll(`li[data-id="${id}"] .p`)].map(b=>b.dataset.f)}
function any(id){const f=files(id);return f.length?f[Math.floor(Math.random()*f.length)]:null}
const ACC={2:'accent-rare',3:'accent-very-rare',4:'accent-legendary',5:'accent-collector'};
function demo(r){stopAll();const p=(id,at)=>{const f=any(id);if(f)snd(f,at)};p('pack-open',0);p('paper-rustle',150);p('card-place',1400);p('jingle',1400);if(ACC[r])p(ACC[r],1400+1420)}
function batch(){stopAll();const p=(id,at)=>{const f=any(id);if(f)snd(f,at)};p('pack-open',0);p('jingle',400);for(let i=0;i<8;i++)p('card-flick',400+i*180);p('accent-legendary',400+7*180+350)}
function save(){localStorage.setItem(KEY,JSON.stringify(st));document.getElementById('count').textContent=Object.keys(st.v).length+' marked'}
document.querySelectorAll('li').forEach(li=>{const v=st.v[li.dataset.id];if(v)li.classList.add(v)});
document.addEventListener('click',e=>{const b=e.target.closest('button');if(!b)return;const li=b.closest('li');
 if(b.dataset.demo)demo(+b.dataset.demo);else if(b.dataset.batch)batch();
 else if(b.classList.contains('p')){stopAll();snd(b.dataset.f,0,li)}
 else if(b.classList.contains('all')){stopAll();files(li.dataset.id).forEach((f,i)=>snd(f,i*1300,li))}
 else if(b.dataset.v){const v=b.dataset.v;li.classList.remove('love','no','maybe');
  if(st.v[li.dataset.id]===v)delete st.v[li.dataset.id];else{li.classList.add(v);st.v[li.dataset.id]=v}save()}});
document.addEventListener('keydown',e=>{if(e.code==='Space'&&e.target.tagName!=='TEXTAREA'){e.preventDefault();stopAll()}});
const note=document.getElementById('note');note.value=st.note;note.oninput=()=>{st.note=note.value;save()};
document.getElementById('copy').onclick=()=>{const by={love:[],maybe:[],no:[]};for(const[id,v]of Object.entries(st.v))by[v].push(id);
 const ok={};by.love.sort().forEach(id=>ok[id]=true);
 const t=`SFX AUDITION\\nship (★): ${by.love.join(', ')}\\nunsure (?): ${by.maybe.join(', ')}\\nno (✗): ${by.no.join(', ')}\\nnotes: ${st.note}\\napproved.json: ${JSON.stringify(ok)}`;
 const done=()=>document.getElementById('copy').textContent='Copied ✓';const show=()=>{let o=document.getElementById('out');if(!o){o=document.createElement('textarea');o.id='out';o.style.cssText='position:fixed;left:32px;right:32px;bottom:76px;height:40vh;background:#120a1c;color:#efe6f7;font:12px monospace;border:1px solid #f0a33a';document.body.appendChild(o)}o.value=t;o.focus();o.select();try{if(document.execCommand('copy'))done()}catch{}};
 if(navigator.clipboard&&window.isSecureContext)navigator.clipboard.writeText(t).then(done,show);else show()};
save();
</script></body></html>"""


def main():
    build()
    host, _, port = os.environ.get('SFX_BIND', '127.0.0.1:8765').rpartition(':')
    handler = partial(SimpleHTTPRequestHandler, directory=stage_dir())
    print(f'audition page: http://{host}:{port}/', flush=True)
    ThreadingHTTPServer((host, int(port)), handler).serve_forever()


if __name__ == '__main__':
    if sys.argv[1:] == ['build']:
        build()
    else:
        main()
