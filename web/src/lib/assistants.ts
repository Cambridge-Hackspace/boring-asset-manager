// How to connect an assistant to BAM!'s MCP endpoint (docs/mcp.md), for the
// account page to show once a personal token is made.

export interface SetupStep {
  label: string;
  hint: string;
  text: string;
}

/** The ways to connect an assistant, each ready to paste. */
export function assistantSetup(baseURL: string, secret: string): SetupStep[] {
  const base = baseURL.replace(/\/+$/, '');
  const endpoint = `${base}/api/v1/mcp`;
  const desktop = {
    mcpServers: {
      bam: { command: 'bam', args: ['mcp', '--url', base], env: { BAM_TOKEN: secret } },
    },
  };
  return [
    {
      label: 'Claude Code',
      hint: '在终端中运行此命令。',
      text: `claude mcp add --transport http bam ${endpoint} --header "Authorization: Bearer ${secret}"`,
    },
    {
      label: 'Claude Desktop，以及能启动程序的助理',
      hint: '将此内容添加到助理的 MCP 配置中。它会运行 bam mcp，因此必须先安装 bam 程序。',
      text: JSON.stringify(desktop, null, 2),
    },
    {
      label: '其他助理',
      hint: '向它提供 MCP 地址，并把令牌作为请求头发送。',
      text: `${endpoint}\nAuthorization: Bearer ${secret}`,
    },
  ];
}
