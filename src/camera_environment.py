import os


def camera_environment():
    env = os.environ.copy()
    if os.name == 'nt' and not env.get('MONAI_CAMERA_LOCAL_KEY'):
        import winreg
        try:
            with winreg.OpenKey(winreg.HKEY_CURRENT_USER, 'Environment') as key:
                env['MONAI_CAMERA_LOCAL_KEY'] = winreg.QueryValueEx(key, 'MONAI_CAMERA_LOCAL_KEY')[0]
        except OSError:
            pass
    return env
