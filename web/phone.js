// Served on the control-enabled loopback viewer only. No Android input or media leaves this machine.
(() => {
  const groups = {
    tracking: ['Auto tracking', {target: ['Track', {
      off: 'Off', baby: 'Baby only', all: 'Everyone, baby first'
    }]}],
    detection: ['Sleep & overlay', {sleep: ['Sleep detection'], overlay: ['App detection frame']}],
    face: ['Face alerts', {covered: ['Covered face'], missing: ['Missing face'],
      faceMode: ['Detect', {always: '24 hours', sleep: 'After sleep'}]}],
    cry: ['Cry detection', {cry: ['Crying'], cooing: ['Cooing'],
      sensitivity: ['Sensitivity', {high:'High', medium:'Medium', low:'Low'}]}],
    alerts: ['Notifications', {sleepAlerts:['Sleep alerts'], faceAlerts:['Face alerts'],
      cryAlerts:['Cry alerts'], fenceAlerts:['Fence alerts']}],
    voice: ['Voice alerts', {voice: ['AI voice alerts']}],
    soothing: ['Cry soothing', {comfort: ['Soothing music']}],
    fence: ['Virtual fence', {fence: ['Fence alerts']}],
    camera: ['Image & night vision', {rotate: ['Rotate 180°'], watermark: ['Watermark'],
      night: ['Night vision', {auto:'Automatic', day:'Day · Color', night:'Night · B&W'}]}],
  };
  const warnings = {
    tracking: 'The physical camera can move. This affects everyone watching.',
    voice: 'This can play sound in the room.',
    soothing: 'This can play music in the room.',
    camera: 'This changes the picture for everyone watching.',
    alerts: 'Disabling notifications can silence alerts. Event recording is separate.',
    detection: 'The app’s sleep detection and its frame are separate from this browser’s display.',
    face: 'This changes which face events are detected.',
    cry: 'This changes when the monitor detects sounds.',
    fence: 'Set the fence area in Monai Baby before enabling alerts.'
  };
  const controls = [];
  const element = (name, text, cls) => {
    const el = document.createElement(name);
    if (text) el.textContent = text;
    if (cls) el.className = cls;
    return el;
  };
  const action = (text, cb) => {
    const button = element('button', text, 'btn');
    button.type = 'button';
    button.addEventListener('click', cb);
    return button;
  };
  const ai = document.getElementById('ai');
  const camera = document.getElementById('camera');
  for (const panel of [ai, camera]) {
    const marker = panel.querySelector('h3:last-of-type');
    while (marker && marker.nextElementSibling) marker.nextElementSibling.remove();
    marker?.remove();
    if (panel === ai) {
      panel.querySelector('h3')?.remove();
      panel.querySelector('p:last-of-type')?.remove();
    }
    panel.append(element('h3', 'Monai Baby · Android'),
      element('p', 'Leave the paired phone unlocked on Live or More. Reading a setting opens its screen on the phone. Wait for it to return before using the app.'));
  }
  let busy = false;
  function disableAll(value) {
    busy = value;
    for (const panel of controls) {
      for (const control of panel.querySelectorAll('button, input, select')) control.disabled = value;
    }
  }
  for (const [group, [title, items]] of Object.entries(groups)) {
    const panel = ['camera', 'alerts'].includes(group) ? camera : ai;
    const box = element('details');
    box.dataset.phoneGroup = group;
    const summary = element('summary', title);
    const body = element('div');
    const status = element('p');
    status.setAttribute('role', 'status');
    const read = action('Read from phone', () => send({group}));
    box.append(summary, body, read, status);
    panel.append(box);
    controls.push(box);
    if (group === 'tracking') box.open = true;
    function show({values, receipt}) {
      body.replaceChildren();
      for (const [key, [name, options]] of Object.entries(items)) {
        if (!Object.hasOwn(values, key)) continue;
        const label = element('label', null, options ? 'line' : 'line switch');
        const control = element(options ? 'select' : 'input');
        control.id = 'phone-' + key;
        if (options) {
          for (const [value, caption] of Object.entries(options)) control.add(new Option(caption, value));
          control.value = values[key];
        } else {
          control.type = 'checkbox';
          control.checked = values[key];
        }
        control.addEventListener('change', () => {
          const value = options ? control.value : control.checked;
          if (options) control.value = values[key];
          else control.checked = values[key];
          if (busy || value === values[key]) return;
          const next = options ? options[value] : value ? 'On' : 'Off';
          if (window.confirm('Set ' + name + ' to “' + next + '” in Monai Baby?\n\n' + warnings[group])) {
            send({group, field:key, value, receipt});
          }
        });
        label.append(element('span', name), control);
        body.append(label);
      }
      body.append(element('p', warnings[group]));
    }
    async function send(request) {
      if (busy) return;
      disableAll(true);
      status.textContent = request.field ? 'Applying and checking in Monai Baby…' : 'Reading Monai Baby on the phone…';
      box.setAttribute('aria-busy', 'true');
      try {
        const reply = await fetch('/api/phone', {
          method:'POST', headers:{'Content-Type':'application/json', 'X-Monai-Control':'phone'},
          body:JSON.stringify(request), cache:'no-store'
        });
        if (reply.status !== 200 && reply.status !== 409) throw new Error();
        const data = await reply.json();
        if (!reply.ok) {
          body.replaceChildren();
          status.textContent = data.error;
          return;
        }
        if (data.group !== group || !data.values || !data.receipt) throw new Error();
        show(data);
        read.textContent = 'Read again';
        status.textContent = 'Checked in the app at ' + new Date().toLocaleTimeString();
      } catch {
        body.replaceChildren();
        status.textContent = 'Could not verify the result. Check the phone before trying again.';
      } finally {
        box.removeAttribute('aria-busy');
        disableAll(false);
      }
    }
  }
  ai.append(element('p', 'Tracking everyone can move the camera. The browser still shows only verified baby rectangles.'));
})();
