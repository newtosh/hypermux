#!/bin/bash
# Test if Claude Code CLI accepts automated input

echo "Testing if Claude Code accepts piped input..."
echo -e "echo hello\n" | timeout 5 claude 2>&1 | head -20

echo -e "\n---\n"
echo "Testing with printf and sleep..."
(sleep 3 && printf "echo test\r") | timeout 8 claude 2>&1 | tail -20
