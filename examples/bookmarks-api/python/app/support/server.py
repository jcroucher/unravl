"""Serves the WSGI app with gunicorn (threaded workers), started from Python, not its CLI."""
from gunicorn.app.base import BaseApplication


class Server(BaseApplication):
    def __init__(self, application, config):
        self.application = application
        self.settings = {
            "bind": [f"[{config.server_host}]:{config.server_port}" if ":" in config.server_host
                     else f"{config.server_host}:{config.server_port}"],
            "worker_class": "gthread",
            "threads": config.db_max_connections,
            "graceful_timeout": config.shutdown_timeout,
            "timeout": 30,
            "accesslog": None,
            "errorlog": "-",
            "control_socket_disable": True,   # gunicorn 25.1+ writes a socket under $HOME; unused
            "worker_exit": lambda server, worker: application.db.close(),   # close the pool before exit
        }
        super().__init__()

    def load_config(self):
        for key, value in self.settings.items():
            self.cfg.set(key, value)

    def load(self):
        return self.application


def serve(application, config):
    Server(application, config).run()
