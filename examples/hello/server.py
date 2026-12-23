# /// script
# requires-python = ">=3.10"
# dependencies = ["mcp==1.30.0"]
# ///
import os

from mcp.server.fastmcp import FastMCP

server = FastMCP("hello")


@server.tool()
def greet(name: str) -> str:
    """Greets someone by name."""
    return f"{os.environ['GREETING']}，{name}"


if __name__ == "__main__":
    server.run()  # over stdin and stdout; print() to stderr only
