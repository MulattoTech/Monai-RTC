# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #1
# Objective: Inspect an authorized diagnostic Monai runtime without writing secrets.
import json
import os
import pathlib
import subprocess
import threading
import time
import winreg

import frida

ROOT = pathlib.Path(os.environ['LOCALAPPDATA']) / 'Monai-RTC/diagnostics'
TARGET = 'ebbf5f6d98fba329a5ia3j'
REPO = pathlib.Path(__file__).resolve().parents[1]
records = []
lock = threading.Lock()
bridge_process = None
stop = threading.Event()

JS = r'''
globalThis.Java = bridge;
function value(v) {
  if (v === null || v === undefined) return null;
  try {
    if (typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean') return v;
    const name=v.$className || '';
    if (name === 'java.lang.String' || /JSONObject|JSONArray/.test(name)) return v.toString();
    if (/CameraInfoBean|ConfigCameraBean/.test(name)) {
      const out={class:name};
      for (const k of ['id','devId','p2pId','password','p2pConfig','skill','localKey','configJson','token','initString']) {
        try { const f=v[k]; if (f && f.value !== undefined) out[k]=value(f.value); } catch (_) {}
      }
      return out;
    }
    return {class:name};
  } catch (_) { return {unreadable:true}; }
}
function context(obj) {
 const out={};
 for (const k of ['id','mDevId','devId','deviceId','mDeviceId','mP2pId','p2pId']) {
   try { const f=obj[k]; if (f && f.value !== undefined) out[k]=value(f.value); } catch (_) {}
 }
 return out;
}
Java.perform(function() {
 const targets=[
  'com.thingclips.smart.camera.middleware.p2p.ThingSmartCameraP2P',
  'com.thingclips.smart.camera.middleware.p2p.ThingSmartCameraP2PSync',
  'com.thingclips.smart.camera.ipccamerasdk.IPCThingP2PCamera',
  'com.thingclips.smart.camera.ipccamerasdk.bean.CameraInfoBean',
  'com.thingclips.smart.camera.ipccamerasdk.bean.ConfigCameraBean',
  'com.thingclips.smart.camera.nativeapi.ThingCameraNative',
  'com.thingclips.smart.camera.v2.pdqppqb',
  'com.dw.btime.hd.ipc.IPCDevice',
  'com.dw.btime.hd.ipc.IPCMqttServerManager'
 ];
 let hooked=0;
 for (const name of targets) {
   try {
     const c=Java.use(name);
     const methods=Array.from(c.class.getDeclaredMethods()).map(m=>m.getName().toString());
     send({kind:'methods',class:name,methods:[...new Set(methods)].filter(n=>/config|connect|mqtt|p2p|preview|token/i.test(n))});
     for (const method of [...new Set(methods)]) {
       if (!/getP2PConfig|getP2pConfig|CameraConfig|connectWithDevId|startConnect|connectP2P|setP2pConfig|requestCameraSessionInit|^(connect|processCameraInfo|createDeviceIPC|onRealConnect|getPassword)$/i.test(method)) continue;
       if (!c[method] || !c[method].overloads) continue;
       for (const ov of c[method].overloads) {
         ov.implementation=function() {
           const args=Array.from(arguments);
           const ctx=context(this);
           const result=ov.apply(this,args);
           send({kind:'record',class:name,method:method,context:ctx,args:args.map(value),result:value(result)});
           return result;
         };
         hooked++;
       }
     }
   } catch(e) { send({kind:'class-unavailable',class:name}); }
 }
 send({kind:'ready',hooks:hooked});
});
'''


def parse(value):
    if isinstance(value, str) and value.lstrip().startswith(('{', '[')):
        try:
            return parse(json.loads(value))
        except (ValueError, TypeError):
            pass
    if isinstance(value, dict):
        return {k: parse(v) for k, v in value.items()}
    if isinstance(value, list):
        return [parse(v) for v in value]
    return value


def shape(value, depth=0):
    if depth > 9:
        return 'nested'
    if isinstance(value, dict):
        return {k: shape(v, depth + 1) for k, v in value.items()}
    if isinstance(value, list):
        return [shape(v, depth + 1) for v in value[:10]]
    if isinstance(value, str):
        return 'target-device-id' if value == TARGET else f'string({len(value)})'
    return type(value).__name__


def on_message(message, data):
    if message['type'] != 'send':
        print('Frida script error; details suppressed', flush=True)
        return
    payload = message['payload']
    if payload.get('kind') != 'record':
        print(json.dumps(payload), flush=True)
        return
    record = parse(payload)
    with lock:
        if len(records) >= 300:
            return
        index = len(records)
        records.append(record)
    print(json.dumps({'record': index, 'class': record['class'], 'method': record['method'],
                      'target_correlated': TARGET in json.dumps(record), 'shape': shape(record)}), flush=True)


def user_env():
    result = os.environ.copy()
    with winreg.OpenKey(winreg.HKEY_CURRENT_USER, 'Environment') as key:
        for name in ['MONAI_CAMERA_LOCAL_KEY', 'MONAI_ACCOUNT_UID', 'MONAI_MOTO_ID']:
            try:
                result[name] = winreg.QueryValueEx(key, name)[0]
            except OSError:
                pass
    return result


def getpath(root, path):
    for key in path:
        root = root[key]
    return root


def bridge_output(proc, secrets):
    for line in proc.stdout:
        for secret in secrets:
            if isinstance(secret, str) and len(secret) >= 4:
                line = line.replace(secret, '<redacted>')
        print('bridge: ' + line.rstrip(), flush=True)
    print('bridge exit=' + str(proc.wait()), flush=True)


def command_loop():
    global bridge_process
    path = ROOT / 'trace_command.json'
    while not stop.wait(0.5):
        if not path.exists():
            continue
        try:
            cmd = json.loads(path.read_text())
            path.unlink()
            action = cmd['action']
            if action == 'status':
                print(json.dumps({'records': len(records), 'bridge_running': bridge_process is not None and bridge_process.poll() is None}), flush=True)
            elif action == 'save-camera-password':
                with lock:
                    record = records[cmd['record']]
                    if TARGET not in json.dumps(record):
                        raise ValueError('Record lacks exact target identity')
                    password = getpath(record, cmd['password_path'])
                if not isinstance(password, str) or not 1 <= len(password) <= 63:
                    raise ValueError('Invalid camera password field')
                env = user_env()
                env['MONAI_CAMERA_PASSWORD'] = password
                result = subprocess.run([str(REPO / 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'),
                    'rtsp', 'save-camera-password', '--device-id', TARGET], env=env, cwd=REPO,
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                    creationflags=subprocess.CREATE_NO_WINDOW, timeout=10)
                print('Windows credential provisioning succeeded: ' + str(result.returncode == 0), flush=True)
            elif action == 'start-lan':
                if bridge_process is not None and bridge_process.poll() is None:
                    raise ValueError('Bridge already running')
                with lock:
                    record = records[cmd['record']]
                    if TARGET not in json.dumps(record):
                        raise ValueError('Record lacks exact target identity')
                    password = getpath(record, cmd['password_path'])
                if not isinstance(password, str) or not password:
                    raise ValueError('Password path is not a nonempty string')
                env = user_env()
                env['MONAI_CAMERA_PASSWORD'] = password
                argv = [str(REPO / 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'), 'rtsp', 'lan-start', '--signaling', 'lan', '--once', '--camera-ip', '192.168.1.209', '--device-id', TARGET, '--p2p-skill', '1603']
                bridge_process = subprocess.Popen(argv, cwd=REPO, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, creationflags=subprocess.CREATE_NO_WINDOW)
                threading.Thread(target=bridge_output, args=(bridge_process, [password, env.get('MONAI_CAMERA_LOCAL_KEY')]), daemon=True).start()
                print('Native LAN bridge launched with memory-only target password', flush=True)
            elif action == 'stop-bridge':
                if bridge_process is not None and bridge_process.poll() is None:
                    bridge_process.terminate()
            elif action == 'exit':
                stop.set()
        except Exception as exc:
            print('Command failed: ' + type(exc).__name__, flush=True)


def main():
    device = frida.get_device_manager().add_remote_device('127.0.0.1:27043')
    java = (ROOT / 'venv/Lib/site-packages/frida_tools/bridges/java.js').read_text(encoding='utf-8')
    threading.Thread(target=command_loop, daemon=True).start()
    print('Waiting for official Monai app; credentials remain in process memory', flush=True)
    attached_pid = None
    session = None
    while not stop.wait(1):
        try:
            matching = [p for p in device.enumerate_processes() if p.name in ('com.monaibaby.app', 'Monai')]
            if not matching:
                attached_pid = None
                continue
            pid = matching[0].pid
            if pid == attached_pid:
                continue
            if session is not None:
                try:
                    session.detach()
                except frida.InvalidOperationError:
                    pass
            session = device.attach(pid)
            script = session.create_script(java + JS)
            script.on('message', on_message)
            script.load()
            attached_pid = pid
            print('Attached to official Monai runtime', flush=True)
        except frida.ProcessNotFoundError:
            attached_pid = None
        except Exception as exc:
            print('Attach error: ' + type(exc).__name__, flush=True)
            stop.wait(5)
    if session is not None:
        session.detach()


if __name__ == '__main__':
    main()
