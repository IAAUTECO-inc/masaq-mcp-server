# gui.py
import sys
import json
import os
import subprocess
import secrets
import time
from PyQt6.QtWidgets import (
    QApplication, QMainWindow, QWidget, QVBoxLayout, QHBoxLayout,
    QPushButton, QTextEdit, QStatusBar, QLabel, QTableWidget, QTableWidgetItem,
    QHeaderView, QTabWidget, QFileDialog, QLineEdit
)
from PyQt6.QtCore import QThread, QObject, pyqtSignal, pyqtSlot, QTimer

# Importe notre client depuis le fichier dédié
from mcp_client import MCPClient, MCPError
# Importe notre système de traduction
import i18n

i18n.load_language(os.getenv("MASAQ_LANG", "fr"))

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
        self.setWindowTitle(i18n.get_text("window_title"))
        self.setGeometry(100, 100, 900, 700)

        # --- Widgets principaux ---
        self.central_widget = QWidget()
        self.setCentralWidget(self.central_widget)
        self.main_layout = QVBoxLayout(self.central_widget)

        # --- Zone de contrôle (haut) ---
        control_widget = QWidget()
        control_layout = QHBoxLayout(control_widget)
        self.label = QLabel(i18n.get_text("workflows_label"))
        self.btn_analyze_processes = QPushButton(i18n.get_text("analyze_processes_btn"))
        self.btn_summarize_log = QPushButton(i18n.get_text("summarize_log_btn"))
        self.btn_check_aide = QPushButton(i18n.get_text("check_aide_btn"))
        self.btn_list_services = QPushButton(i18n.get_text("list_services_btn"))
        self.btn_toggle_auto_refresh = QPushButton(i18n.get_text("start_auto_refresh_btn"))
        self.btn_toggle_auto_refresh.setCheckable(True)
        control_layout.addWidget(self.label)
        control_layout.addWidget(self.btn_analyze_processes)
        control_layout.addWidget(self.btn_summarize_log)
        control_layout.addWidget(self.btn_check_aide)
        control_layout.addWidget(self.btn_list_services)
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

        self.aide_report_view = QTextEdit()
        self.aide_report_view.setReadOnly(True)
        self.aide_report_view.setFontFamily("Courier")

        self.services_table = QTableWidget()
        self.services_table.setSortingEnabled(True)

        # --- Onglet Chat IA ---
        self.ai_chat_widget = QWidget()
        ai_chat_layout = QVBoxLayout(self.ai_chat_widget)
        self.ai_chat_history = QTextEdit()
        self.ai_chat_history.setReadOnly(True)
        ai_chat_input_layout = QHBoxLayout()
        self.ai_chat_input = QLineEdit()
        self.ai_chat_input.setPlaceholderText(i18n.get_text("chat_placeholder"))
        self.btn_send_chat = QPushButton(i18n.get_text("send_btn"))
        self.btn_clear_context = QPushButton(i18n.get_text("clear_context_btn"))
        ai_chat_input_layout.addWidget(self.ai_chat_input)
        ai_chat_input_layout.addWidget(self.btn_send_chat)
        ai_chat_input_layout.addWidget(self.btn_clear_context)
        ai_chat_layout.addWidget(self.ai_chat_history)
        ai_chat_layout.addLayout(ai_chat_input_layout)

        self.tabs.addTab(self.process_table, i18n.get_text("process_list_tab"))
        self.tabs.addTab(self.log_summary_view, i18n.get_text("log_summary_tab"))
        self.tabs.addTab(self.aide_report_view, i18n.get_text("aide_report_tab"))
        self.tabs.addTab(self.services_table, i18n.get_text("services_tab"))
        self.tabs.addTab(self.ai_chat_widget, i18n.get_text("ai_chat_tab"))
        self.tabs.addTab(self.log_view, i18n.get_text("raw_logs_tab"))

        self.main_layout.addWidget(control_widget)
        self.main_layout.addWidget(self.tabs)

        self.setStatusBar(QStatusBar(self))

        # --- Connexions ---
        self.btn_analyze_processes.clicked.connect(self.run_manual_process_analysis)
        self.btn_summarize_log.clicked.connect(self.run_log_summary_workflow)
        self.btn_toggle_auto_refresh.toggled.connect(self.toggle_process_auto_refresh)
        self.btn_send_chat.clicked.connect(self.run_ai_chat)
        self.ai_chat_input.returnPressed.connect(self.run_ai_chat)
        self.btn_check_aide.clicked.connect(self.run_aide_check_workflow)
        self.btn_list_services.clicked.connect(self.run_list_services_workflow)
        self.btn_clear_context.clicked.connect(self.clear_ai_chat_context)

        # --- Initialisation du client ---
        self.client = None
        self.session_token = None
        self.ai_conversation_history = []
        self.last_workflow_context = None
        self.worker_thread = None

        # --- Timer for auto-refresh ---
        self.process_refresh_timer = QTimer(self)
        self.process_refresh_timer.setInterval(10000)  # 10 seconds
        self.process_refresh_timer.timeout.connect(self.run_auto_process_refresh)

        self.start_mcp_client()

    def start_mcp_client(self):
        if self.client: return True
        
        server_binary = "./masaq-mcp-server"
        self.log_message(i18n.get_text("compiling_server_msg"))
        QApplication.processEvents()

        build_proc = subprocess.run(
            ["go", "build", "-o", server_binary, "./cmd/masaq-mcp-server"],
            capture_output=True, text=True
        )
        if build_proc.returncode != 0:
            self.log_message(i18n.get_text("compilation_failed_msg", build_proc.stderr))
            return False
        
        self.log_message(i18n.get_text("server_compiled_msg"))
        try:
            # Generate a secure token for this session
            self.session_token = secrets.token_hex(32)

            self.client = MCPClient(server_binary, auth_token=self.session_token)
            server_info = self.client.initialize()
            self.log_message(i18n.get_text("client_initialized_msg", server_info['serverInfo']['name'], server_info['serverInfo']['version']))
            return True
        except Exception as e:
            self.log_message(i18n.get_text("client_start_failed_msg", e))
            self.client = None
            return False

    def log_message(self, message):
        self.log_view.append(i18n.get_text("log_message_with_time", time.strftime('%H:%M:%S'), message))
        self.statusBar().showMessage(message, 5000)

    def run_manual_process_analysis(self):
        if not self.client:
            self.log_message("Client MCP non démarré. Tentative de redémarrage...")
            if not self.start_mcp_client():
                return

        self.log_message(i18n.get_text("manual_process_analysis_start_msg"))
        self.btn_analyze_processes.setEnabled(False)
        self.tabs.setCurrentWidget(self.process_table) # Afficher l'onglet des processus
        self.run_task("system_listProcesses", {}, self.handle_manual_process_result)

    def run_auto_process_refresh(self):
        if not self.client:
            self.log_message("Client MCP non démarré. Tentative de redémarrage...")
            if not self.start_mcp_client():
                return

        self.log_message(i18n.get_text("auto_process_refresh_start_msg"))
        self.tabs.setCurrentWidget(self.process_table)
        # Use a separate handler for auto-refresh to avoid triggering the LLM
        self.run_task("system_listProcesses", {}, self.handle_auto_process_result)

    def run_log_summary_workflow(self):
        if not self.client:
            self.log_message("Client MCP non démarré. Tentative de redémarrage...")
            if not self.start_mcp_client():
                return

        # Use QFileDialog for a better user experience
        file_path, _ = QFileDialog.getOpenFileName(self, i18n.get_text("select_log_file_title"), "", i18n.get_text("log_files_filter"))
        
        if not file_path:
            self.log_message(i18n.get_text("operation_cancelled_msg"))
            return

        self.log_message(i18n.get_text("log_summary_start_msg", file_path))
        self.btn_summarize_log.setEnabled(False)
        self.tabs.setCurrentWidget(self.log_summary_view)
        self.log_summary_view.clear()

        # Set the whitelist directory for the server process
        log_dir = os.path.dirname(file_path)
        self.client.env["MASAQ_LOG_DIRECTORY_WHITELIST"] = log_dir
        
        self.run_task("filesystem_readLogTail", {"path": file_path, "lines": 50}, self.handle_log_summary_result)

    def run_ai_chat(self):
        if not self.client:
            self.log_message(i18n.get_text("client_not_started_msg"))
            return

        user_text = self.ai_chat_input.text().strip()
        if not user_text:
            return

        self.log_message(i18n.get_text("ai_chat_question_msg", user_text))
        self.ai_chat_history.append(i18n.get_text("you_chat_prefix", user_text))
        self.ai_chat_input.clear()
        self.btn_send_chat.setEnabled(False)
        self.btn_clear_context.setEnabled(False)
        self.tabs.setCurrentWidget(self.ai_chat_widget)

        # --- Construction du prompt avec contexte et historique ---
        prompt_parts = []
        if self.last_workflow_context:
            self.log_message(i18n.get_text("using_context_msg"))
            prompt_parts.append(i18n.get_text("context_header", self.last_workflow_context))

        if self.ai_conversation_history:
            history_str = "\n".join([f"{msg['role']}: {msg['content']}" for msg in self.ai_conversation_history])
            prompt_parts.append(i18n.get_text("history_header", history_str))

        prompt_parts.append(i18n.get_text("question_header", user_text))
        final_task = "\n\n".join(prompt_parts)
        
        self.ai_conversation_history.append({"role": "user", "content": user_text})

        # We use the 'task' parameter for the user's question.
        self.run_task("llm_analyzeText", {"text": "", "task": final_task}, self.handle_ai_chat_result)

    def run_aide_check_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("client_not_started_msg"))
            return

        self.log_message(i18n.get_text("aide_check_start_msg"))
        self.btn_check_aide.setEnabled(False)
        self.tabs.setCurrentWidget(self.aide_report_view)
        self.aide_report_view.clear()
        self.aide_report_view.append(f"<i>{i18n.get_text('aide_check_warning_msg')}</i>\n")

        # This handler is specific to the AIDE check result
        self.run_task("security_checkAideIntegrity", {}, self.handle_aide_check_result)

    def run_list_services_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("client_not_started_msg"))
            return

        self.log_message(i18n.get_text("list_services_start_msg"))
        self.btn_list_services.setEnabled(False)
        self.tabs.setCurrentWidget(self.services_table)
        self.run_task("services_listSystemdServices", {}, self.handle_list_services_result)

    def clear_ai_chat_context(self):
        """Efface le contexte de conversation de l'IA."""
        self.last_workflow_context = None
        self.ai_conversation_history = []
        self.log_message(i18n.get_text("context_cleared_msg"))
        self.ai_chat_history.append(f"<i>{i18n.get_text('context_cleared_msg')}</i>")

    def toggle_process_auto_refresh(self, checked):
        if checked:
            self.process_refresh_timer.start()
            self.btn_toggle_auto_refresh.setText(i18n.get_text("stop_auto_refresh_btn"))
            self.log_message(i18n.get_text("auto_refresh_started_msg"))
            self.run_auto_process_refresh()  # Run once immediately
        else:
            self.process_refresh_timer.stop()
            self.btn_toggle_auto_refresh.setText(i18n.get_text("start_auto_refresh_btn"))
            self.log_message(i18n.get_text("auto_refresh_stopped_msg"))

    def handle_manual_process_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']
        
        if tool_name == "system_listProcesses":
            self.log_message(i18n.get_text("process_list_received_msg"))
            self.update_process_table(content)
            
            self.log_message(i18n.get_text("sending_to_llm_msg"))
            analysis_task = "From the following JSON list of processes, identify the process (by name and PID) that uses the most CPU. Respond with only the name and PID."
            self.run_task("llm_analyzeText", {"text": content, "task": analysis_task}, self.handle_manual_process_result)

        elif tool_name == "llm_analyzeText":
            self.log_message(i18n.get_text("llm_analysis_received_msg"))
            self.log_message(i18n.get_text("llm_identified_msg", content))
            self.last_workflow_context = content
            self.log_message(i18n.get_text("context_set_msg"))
            self.btn_analyze_processes.setEnabled(True)

    def handle_auto_process_result(self, tool_name, result_json):
        # This handler only updates the table and does not trigger the LLM
        if tool_name == "system_listProcesses":
            self.log_message(i18n.get_text("auto_process_list_received_msg"))
            result_data = json.loads(result_json)
            processes_list_json = result_data['content'][0]['text']
            self.update_process_table(processes_list_json)

    def handle_log_summary_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']

        if tool_name == "filesystem_readLogTail":
            self.log_message(i18n.get_text("log_content_received_msg"))
            self.log_summary_view.append(i18n.get_text("log_extract_header"))
            self.log_summary_view.append(content)
            self.log_summary_view.append(i18n.get_text("log_summary_separator"))

            summarization_task = "Summarize the following log entries in one or two sentences, focusing on the most critical events."
            self.run_task("llm_analyzeText", {"text": content, "task": summarization_task}, self.handle_log_summary_result)

        elif tool_name == "llm_analyzeText":
            self.log_message(i18n.get_text("llm_summary_received_msg"))
            self.log_summary_view.append(i18n.get_text("ai_summary_header"))
            self.log_summary_view.append(content)
            self.last_workflow_context = content
            self.log_message(i18n.get_text("context_set_msg"))
            self.btn_summarize_log.setEnabled(True)

    def handle_ai_chat_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        llm_response = result_data['content'][0]['text']

        self.log_message(i18n.get_text("llm_response_received_msg"))
        self.ai_conversation_history.append({"role": "assistant", "content": llm_response})
        self.ai_chat_history.append(i18n.get_text("ai_chat_prefix", llm_response))
        self.btn_send_chat.setEnabled(True)
        self.btn_clear_context.setEnabled(True)

    def handle_aide_check_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        aide_report = result_data['content'][0]['text']

        self.log_message(i18n.get_text("aide_check_finished_msg"))
        self.aide_report_view.append("\n" + "="*20 + "\n")
        self.aide_report_view.append(aide_report)
        self.btn_check_aide.setEnabled(True)

    def handle_list_services_result(self, tool_name, result_json):
        self.log_view.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        services_list_json = result_data['content'][0]['text']
        
        self.log_message(i18n.get_text("services_list_received_msg"))
        self.update_services_table(services_list_json)
        
        self.last_workflow_context = services_list_json
        self.log_message(i18n.get_text("context_set_msg"))
        self.btn_list_services.setEnabled(True)

    def update_process_table(self, processes_json_str):
        try:
            processes = json.loads(processes_json_str)
        except json.JSONDecodeError:
            self.display_error(i18n.get_text("decode_process_list_error_msg"))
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

    def update_services_table(self, services_json_str):
        try:
            services = json.loads(services_json_str)
        except json.JSONDecodeError:
            self.display_error(i18n.get_text("decode_services_list_error_msg"))
            return

        headers = ["Unit", "Load", "Active", "Sub", "Description"]
        self.services_table.setColumnCount(len(headers))
        self.services_table.setHorizontalHeaderLabels(headers)
        self.services_table.setRowCount(len(services))

        for row, service in enumerate(services):
            self.services_table.setItem(row, 0, QTableWidgetItem(service.get("unit", "")))
            self.services_table.setItem(row, 1, QTableWidgetItem(service.get("load", "")))
            self.services_table.setItem(row, 2, QTableWidgetItem(service.get("active", "")))
            self.services_table.setItem(row, 3, QTableWidgetItem(service.get("sub", "")))
            self.services_table.setItem(row, 4, QTableWidgetItem(service.get("description", "")))
        
        self.services_table.horizontalHeader().setSectionResizeMode(QHeaderView.ResizeMode.ResizeToContents)
        self.services_table.horizontalHeader().setSectionResizeMode(4, QHeaderView.ResizeMode.Stretch)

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
        self.log_message(i18n.get_text("task_failed_msg", error_message))
        self.btn_analyze_processes.setEnabled(True)
        self.btn_summarize_log.setEnabled(True)
        self.btn_send_chat.setEnabled(True)
        self.btn_check_aide.setEnabled(True)
        self.btn_list_services.setEnabled(True)
        self.btn_clear_context.setEnabled(True)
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
