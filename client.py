# gui.py
import sys
import json
import os
import subprocess
import time
from PyQt6.QtWidgets import (
    QApplication, QMainWindow, QWidget, QVBoxLayout, QHBoxLayout,
    QPushButton, QTextEdit, QStatusBar, QLabel, QTableWidget, QTableWidgetItem,
    QHeaderView, QTabWidget, QFileDialog
)
from PyQt6.QtCore import QThread, QObject, pyqtSignal, pyqtSlot, QTimer

# Importe notre client depuis le fichier dédié
from mcp_client import MCPClient, MCPError

# Le Worker exécute une tâche dans un thread séparé pour ne pas bloquer l'interface
class Worker(QObject):
    finished = pyqtSignal()
    error = pyqtSignal(str)
    result = pyqtSignal(str, str) # tool_name, result_json

    def __init__(self, client, tool_name, args):
        super().__init__()
        self.client = client
        self.tool_name = tool_name
        self.args = args

    @pyqtSlot()
    def run(self):
        try:
            res = self.client.call(self.tool_name, self.args)
            self.result.emit(self.tool_name, json.dumps(res, indent=2))
        except Exception as e:
            self.error.emit(str(e))
        finally:
            self.finished.emit()

# La fenêtre principale de notre application
class MainWindow(QMainWindow):
    def __init__(self):
        super().__init__()
        self.setWindowTitle("Masaq MCP Client")
        self.setGeometry(100, 100, 900, 700)

        # --- Widgets principaux ---
        self.central_widget = QWidget()
        self.setCentralWidget(self.central_widget)
        self.main_layout = QVBoxLayout(self.central_widget)

        # --- Zone de contrôle (haut) ---
        control_widget = QWidget()
        control_layout = QHBoxLayout(control_widget)
        self.label = QLabel("Workflows disponibles :")
        self.btn_analyze_processes = QPushButton("Analyser les processus (Manuel)")
        self.btn_summarize_log = QPushButton("Résumer un fichier de log via IA")
        self.btn_toggle_auto_refresh = QPushButton("Démarrer l'auto-refresh")
        self.btn_toggle_auto_refresh.setCheckable(True)
        control_layout.addWidget(self.label)
        control_layout.addWidget(self.btn_analyze_processes)
        control_layout.addWidget(self.btn_summarize_log)
        control_layout.addStretch()
        control_layout.addWidget(self.btn_toggle_auto_refresh)
        
        # --- Zone d'affichage (onglets) ---
        self.tabs = QTabWidget()
        self.log_view = QTextEdit()
        self.log_view.setReadOnly(True)
        self.log_view.setFontFamily("Courier")

        self.process_table = QTableWidget()
        self.process_table.setSortingEnabled(True)

        self.log_summary_view = QTextEdit()
        self.log_summary_view.setReadOnly(True)

        self.tabs.addTab(self.process_table, "Liste des Processus")
        self.tabs.addTab(self.log_summary_view, "Résumé de Log")
        self.tabs.addTab(self.log_view, "Logs & Résultats Bruts")

        self.main_layout.addWidget(control_widget)
        self.main_layout.addWidget(self.tabs)

        self.setStatusBar(QStatusBar(self))

        # --- Connexions ---
        self.btn_analyze_processes.clicked.connect(self.run_manual_process_analysis)
        self.btn_summarize_log.clicked.connect(self.run_log_summary_workflow)
        self.btn_toggle_auto_refresh.toggled.connect(self.toggle_process_auto_refresh)

        # --- Initialisation du client ---
        self.client = None
        self.worker_thread = None

        # --- Timer for auto-refresh ---
        self.process_refresh_timer = QTimer(self)
        self.process_refresh_timer.setInterval(10000)  # 10 seconds
        self.process_refresh_timer.timeout.connect(self.run_auto_process_refresh)

        self.start_mcp_client()

    def start_mcp_client(self):
        if self.client: return True
        
        server_binary = "./masaq-mcp-server"
        self.log_message("Compilation du serveur Go...")
        QApplication.processEvents()

        build_proc = subprocess.run(
            ["go", "build", "-o", server_binary, "./cmd/github-mcp-server"],
            capture_output=True, text=True
        )
        if build_proc.returncode != 0:
            self.log_message(f"ERREUR: La compilation du serveur a échoué.\n{build_proc.stderr}")
            return False
        
        self.log_message("Serveur compilé. Démarrage du client MCP...")
        try:
            self.client = MCPClient(server_binary)
            server_info = self.client.initialize()
            self.log_message(f"Client initialisé. Serveur : {server_info['serverInfo']['name']} v{server_info['serverInfo']['version']}")
            return True
        except Exception as e:
            self.log_message(f"ERREUR: Impossible de démarrer le client : {e}")
            self.client = None
            return False

    def log_message(self, message):
        self.log_view.append(f"[{time.strftime('%H:%M:%S')}] {message}")
        self.statusBar().showMessage(message, 5000)

    def run_manual_process_analysis(self):
        if not self.client:
            self.log_message("Client MCP non démarré. Tentative de redémarrage...")
            if not self.start_mcp_client():
                return

        self.log_message("Démarrage du workflow 'Analyse des processus' (manuel)...")
        self.btn_analyze_processes.setEnabled(False)
        self.tabs.setCurrentWidget(self.process_table) # Afficher l'onglet des processus
        self.run_task("system_listProcesses", {}, self.handle_manual_process_result)

    def run_auto_process_refresh(self):
        if not self.client:
            self.log_message("Client MCP non démarré. Tentative de redémarrage...")
            if not self.start_mcp_client():
                return

        self.log_message("Auto-refresh des processus...")
        self.tabs.setCurrentWidget(self.process_table)
        # Use a separate handler for auto-refresh to avoid triggering the LLM
        self.run_task("system_listProcesses", {}, self.handle_auto_process_result)

    def run_log_summary_workflow(self):
        if not self.client:
            self.log_message("Client MCP non démarré. Tentative de redémarrage...")
            if not self.start_mcp_client():
                return

        # Use QFileDialog for a better user experience
        file_path, _ = QFileDialog.getOpenFileName(self, "Sélectionner un fichier de log", "", "Log Files (*.log);;All Files (*)")
        
        if not file_path:
            self.log_message("Opération annulée par l'utilisateur.")
            return

        self.log_message(f"Démarrage du workflow 'Résumé de log' pour {file_path}...")
        self.btn_summarize_log.setEnabled(False)
        self.tabs.setCurrentWidget(self.log_summary_view)
        self.log_summary_view.clear()

        # Set the whitelist directory for the server process
        log_dir = os.path.dirname(file_path)
        self.client.env["MASAQ_LOG_DIRECTORY_WHITELIST"] = log_dir
        
        self.run_task("filesystem_readLogTail", {"path": file_path, "lines": 50}, self.handle_log_summary_result)

    def toggle_process_auto_refresh(self, checked):
        if checked:
            self.process_refresh_timer.start()
            self.btn_toggle_auto_refresh.setText("Arrêter l'auto-refresh")
            self.log_message("Auto-refresh des processus démarré (toutes les 10s).")
            self.run_auto_process_refresh()  # Run once immediately
        else:
            self.process_refresh_timer.stop()
            self.btn_toggle_auto_refresh.setText("Démarrer l'auto-refresh")
            self.log_message("Auto-refresh des processus arrêté.")

    def handle_manual_process_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']
        
        if tool_name == "system_listProcesses":
            self.log_message("Liste des processus reçue. Mise à jour du tableau...")
            self.update_process_table(content)
            
            self.log_message("Envoi de la liste au LLM pour analyse...")
            analysis_task = "From the following JSON list of processes, identify the process (by name and PID) that uses the most CPU. Respond with only the name and PID."
            self.run_task("llm_analyzeText", {"text": content, "task": analysis_task}, self.handle_manual_process_result)

        elif tool_name == "llm_analyzeText":
            self.log_message("Analyse du LLM reçue.")
            self.log_message(f"IA a identifié : {content}")
            self.btn_analyze_processes.setEnabled(True)

    def handle_auto_process_result(self, tool_name, result_json):
        # This handler only updates the table and does not trigger the LLM
        if tool_name == "system_listProcesses":
            self.log_message("Liste des processus (auto) reçue.")
            result_data = json.loads(result_json)
            processes_list_json = result_data['content'][0]['text']
            self.update_process_table(processes_list_json)

    def handle_log_summary_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']

        if tool_name == "filesystem_readLogTail":
            self.log_message("Contenu du log récupéré. Envoi au LLM pour résumé...")
            self.log_summary_view.append("--- Extrait du Log ---\n")
            self.log_summary_view.append(content)
            self.log_summary_view.append("\n" + "="*20 + "\n")

            summarization_task = "Summarize the following log entries in one or two sentences, focusing on the most critical events."
            self.run_task("llm_analyzeText", {"text": content, "task": summarization_task}, self.handle_log_summary_result)

        elif tool_name == "llm_analyzeText":
            self.log_message("Résumé du LLM reçu.")
            self.log_summary_view.append("--- Résumé par l'IA ---\n")
            self.log_summary_view.append(content)
            self.btn_summarize_log.setEnabled(True)

    def update_process_table(self, processes_json_str):
        try:
            processes = json.loads(processes_json_str)
        except json.JSONDecodeError:
            self.display_error("Impossible de décoder la liste des processus.")
            return

        headers = ["PID", "Name", "Username", "CPU %", "Memory %", "Command Line"]
        self.process_table.setColumnCount(len(headers))
        self.process_table.setHorizontalHeaderLabels(headers)
        self.process_table.setRowCount(len(processes))

        for row, proc in enumerate(processes):
            self.process_table.setItem(row, 0, QTableWidgetItem(str(proc.get("pid", ""))))
            self.process_table.setItem(row, 1, QTableWidgetItem(proc.get("name", "")))
            self.process_table.setItem(row, 2, QTableWidgetItem(proc.get("username", "")))
            self.process_table.setItem(row, 3, QTableWidgetItem(f"{proc.get('cpuPercent', 0):.2f}"))
            self.process_table.setItem(row, 4, QTableWidgetItem(f"{proc.get('memPercent', 0):.2f}"))
            self.process_table.setItem(row, 5, QTableWidgetItem(proc.get("cmdline", "")))
        
        self.process_table.horizontalHeader().setSectionResizeMode(QHeaderView.ResizeMode.ResizeToContents)
        self.process_table.horizontalHeader().setSectionResizeMode(5, QHeaderView.ResizeMode.Stretch) # La colonne 'Cmdline' prend l'espace restant

    def run_task(self, tool_name, args, result_handler):
        self.worker_thread = QThread()
        self.worker = Worker(self.client, tool_name, args)
        self.worker.moveToThread(self.worker_thread)

        self.worker_thread.started.connect(self.worker.run)
        self.worker.finished.connect(self.worker_thread.quit)
        self.worker.finished.connect(self.worker.deleteLater)
        self.worker_thread.finished.connect(self.worker_thread.deleteLater)
        self.worker.result.connect(result_handler)
        self.worker.error.connect(self.display_error)
        
        self.worker_thread.start()

    def display_error(self, error_message):
        self.log_message(f"ERREUR: La tâche a échoué : {error_message}")
        self.btn_analyze_processes.setEnabled(True)
        self.btn_summarize_log.setEnabled(True)
        # Also stop the timer on error to avoid repeated failures
        if self.process_refresh_timer.isActive():
            self.btn_toggle_auto_refresh.setChecked(False)

    def closeEvent(self, event):
        if self.client:
            self.client.close()
        event.accept()

if __name__ == "__main__":
    app = QApplication(sys.argv)
    window = MainWindow()
    window.show()
    sys.exit(app.exec())
