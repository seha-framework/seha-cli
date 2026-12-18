@echo off
rem Local SEHA CLI for this Python project (Windows).
cd /d "%~dp0"
set "PYTHONPATH=vendor"
python -m seha.lode %*
