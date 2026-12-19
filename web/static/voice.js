// La llamada vive fuera de #board para sobrevivir a los cambios de turno.
(() => {
  'use strict';
  const byId = id => document.getElementById(id);
  const panel = byId('voice');
  if (!panel) return;
  const join = byId('voice-on'), mute = byId('voice-mute'), hangup = byId('voice-off');
  const status = byId('voice-status');
  const encode = bytes => btoa(String.fromCharCode(...bytes));
  const decode = text => Uint8Array.from(atob(text), c => c.charCodeAt(0));
  const algorithm = {name:'ECDH', namedCurve:'P-256'};
  const quick = byId('quick-mic');
  quick.onclick = () => mute.click();
  let call;

  function showMic(muted) {
    mute.textContent = muted ? 'Reactivar' : 'Silenciar';
    quick.title = mute.textContent + ' micrófono';
    quick.setAttribute('aria-label',quick.title);
    for (const btn of [quick,mute]) {
      btn.hidden = false;
      btn.setAttribute('aria-pressed',String(muted));
    }
  }

  function closePeer(peer) {
    peer.pc?.close();
    peer.audio?.pause();
    if (peer.audio) peer.audio.srcObject = null;
  }

  function leave(message = '') {
    const s = call;
    call = null;
    if (s) {
      clearTimeout(s.timer);
      s.stream?.getTracks().forEach(t => t.stop());
      s.peers.forEach(closePeer);
      s.ctx.close().catch(() => {});
      fetch(panel.dataset.url, {method:'POST', keepalive:true,
        body:JSON.stringify({ID:s.id, Leave:true})}).catch(() => {});
    }
    join.hidden = join.disabled = false;
    quick.hidden = hangup.hidden = mute.hidden = true;
    status.textContent = message;
  }

  async function makeKey(s, raw) {
    const key = await crypto.subtle.importKey('raw', decode(raw), algorithm, false, []);
    return crypto.subtle.deriveKey({name:'ECDH', public:key}, s.keys.privateKey,
      {name:'AES-GCM', length:256}, false, ['encrypt','decrypt']);
  }

  function queue(s, peer, kind, data) {
    if (s !== call || s.peers.get(peer.id) !== peer) return;
    if (kind === 'audio') {
      // No acumular audio atrasado si la red se vuelve lenta.
      s.queue = s.queue.filter(p => p.Kind !== kind || p.To !== peer.id);
    }
    s.queue.push({To:peer.id, Kind:kind, Data:data});
  }

  async function sendFrame(s, frame) {
    if (call !== s || s.muted) return;
    for (const p of s.peers.values()) {
      if (p.direct || !p.key) continue;
      const iv = crypto.getRandomValues(new Uint8Array(12));
      const data = await crypto.subtle.encrypt({name:'AES-GCM', iv}, p.key, frame);
      if (!s.muted) queue(s, p, 'audio', encode([...iv, ...new Uint8Array(data)]));
    }
  }

  async function playFrame(s, p, data) {
    if (p.direct || !p.key) return;
    const packet = decode(data);
    const pcm = await crypto.subtle.decrypt({name:'AES-GCM', iv:packet.slice(0,12)},
      p.key, packet.slice(12));
    if (s !== call || pcm.byteLength !== 2560 || p.direct) return;
    const b = s.ctx.createBuffer(1,1280,8000);
    b.copyToChannel(Float32Array.from(new Int16Array(pcm), x => x/32768),0);
    const src = s.ctx.createBufferSource();
    src.buffer = b;
    src.connect(s.ctx.destination);
    const now = s.ctx.currentTime;
    if (!p.next || p.next < now || p.next > now + .8) p.next = now + .12;
    src.start(p.next);
    p.next += b.duration;
  }

  async function connect(s, member) {
    const p = {id:member.ID, ice:[]};
    s.peers.set(p.id,p);
    p.key = await makeKey(s,member.Key).catch(() => null);
    if (s !== call || !window.RTCPeerConnection) return;
    const pc = p.pc = new RTCPeerConnection({iceServers:[{urls:'stun:stun.l.google.com:19302'}]});
    pc.onicecandidate = e => {
      if (e.candidate) queue(s,p,'ice',JSON.stringify(e.candidate));
    };
    const update = () => {
      p.direct = pc.connectionState === 'connected' && !!p.playing;
      if (p.audio) p.audio.muted = !p.direct;
    };
    pc.onconnectionstatechange = update;
    pc.ontrack = e => {
      if (e.track.kind !== 'audio' || p.audio || s !== call) return;
      const audio = p.audio = new Audio();
      audio.autoplay = true;
      audio.setAttribute('playsinline','');
      audio.srcObject = new MediaStream([e.track]);
      audio.onplaying = () => { p.playing = true; update(); };
      audio.onpause = audio.onerror = () => { p.playing = false; update(); };
      audio.play().catch(() => { p.playing = false; update(); });
    };
    pc.addTrack(s.stream.getAudioTracks()[0],s.stream);
    if (s.id < p.id) await describe(s,p,await pc.createOffer());
  }

  async function describe(s,p,desc) {
    await p.pc.setLocalDescription(desc);
    queue(s,p,desc.type,desc.sdp);
  }

  async function receive(s,p,msg) {
    if (msg.Kind === 'audio') return playFrame(s,p,msg.Data);
    const pc = p.pc;
    if (!pc) return;
    if (msg.Kind === 'ice') {
      const ice = JSON.parse(msg.Data);
      if (pc.remoteDescription) await pc.addIceCandidate(ice);
      else if (p.ice.length < 40) p.ice.push(ice);
      return;
    }
    await pc.setRemoteDescription({type:msg.Kind,sdp:msg.Data});
    for (const ice of p.ice.splice(0)) await pc.addIceCandidate(ice);
    if (msg.Kind === 'offer') await describe(s,p,await pc.createAnswer());
  }

  async function sync(s) {
    if (s !== call) return;
    const start = performance.now();
    try {
      const packets = s.queue.splice(0,12);
      const res = await fetch(panel.dataset.url,{method:'POST',signal:AbortSignal.timeout(4500),
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({ID:s.id, Key:s.pub, Join:!s.joined, Muted:s.muted, Packets:packets})});
      if (s !== call) return;
      if (res.status === 403 || res.status === 409) return leave('Sesión de voz cerrada.');
      if (!res.ok) throw Error();
      const data = await res.json();
      if (s !== call) return;
      s.joined = true;
      s.errors = 0;
      const members = data.Members || [];
      for (const [id,p] of s.peers) {
        if (!members.some(m => m.ID === id)) { closePeer(p); s.peers.delete(id); }
      }
      for (const m of members) {
        if (!s.peers.has(m.ID)) await connect(s,m).catch(() => {});
      }
      for (const msg of data.Packets || []) {
        const p = s.peers.get(msg.From);
        if (p) await receive(s,p,msg).catch(() => {});
      }
      if (s !== call) return;
      const names = members.map(m => m.Name + (m.Muted ? ' (silencio)' : ''));
      const failed = [...s.peers.values()].some(p => !p.direct && (!s.worklet || !p.key));
      status.textContent = (s.muted ? 'Micrófono apagado' : 'Micrófono activo') +
        ' · ' + (names.join(', ') || 'Esperando a otros jugadores') +
        (failed ? ' · Sin conexión con algún jugador' : '');
    } catch {
      if (s !== call) return;
      if (++s.errors >= 3) return leave('Se perdió la conexión de voz.');
      status.textContent = 'Reconectando voz…';
    }
    const relay = [...s.peers.values()].some(p => !p.direct);
    s.timer = setTimeout(() => sync(s),Math.max(20,(relay ? 145 : 650)-(performance.now()-start)));
  }

  join.onclick = async () => {
    if (!navigator.mediaDevices?.getUserMedia || !window.AudioContext || !crypto.subtle) {
      status.textContent = 'La voz requiere HTTPS o localhost y un navegador compatible.';
      return;
    }
    join.disabled = true;
    status.textContent = 'Solicitando micrófono…';
    try {
      const s = call = {id:crypto.randomUUID().replaceAll('-',''), peers:new Map(),
        queue:[], errors:0, muted:false, ctx:new AudioContext()};
      await s.ctx.resume();
      const stream = await navigator.mediaDevices.getUserMedia({audio:{
        echoCancellation:true,noiseSuppression:true,autoGainControl:true}});
      if (call !== s) {stream.getTracks().forEach(t => t.stop());return;}
      s.stream = stream;
      stream.getAudioTracks()[0].onended = () => {if (s === call) leave('Micrófono desconectado.');};
      s.keys = await crypto.subtle.generateKey(algorithm,false,['deriveKey']);
      s.pub = encode(new Uint8Array(await crypto.subtle.exportKey('raw',s.keys.publicKey)));
      if (s.ctx.audioWorklet) {
        try {
          await s.ctx.audioWorklet.addModule('/static/voice-frame.js');
          s.worklet = new AudioWorkletNode(s.ctx,'voice-frame');
          s.worklet.port.onmessage = e => sendFrame(s,e.data).catch(() => {});
          s.ctx.createMediaStreamSource(stream).connect(s.worklet).connect(s.ctx.destination);
        } catch { /* WebRTC sigue disponible. */ }
      }
      if (s !== call) return;
      join.hidden = true;
      hangup.hidden = false;
      showMic(false);
      sync(s);
    } catch { leave('No se pudo activar la voz. Revisa el micrófono y los permisos.'); }
  };
  mute.onclick = () => {
    const s = call;
    s.muted = !s.muted;
    s.stream.getAudioTracks()[0].enabled = !s.muted;
    s.ctx.resume();
    showMic(s.muted);
  };
  hangup.onclick = () => leave();
  window.addEventListener('pagehide',() => leave());
  new MutationObserver(() => {
    if (call && document.querySelector('[data-expelled]')) leave();
  }).observe(byId('board'),{childList:true});
})();
