package ssh_terminal

// 工作台只读这两个访问器：它需要知道「此刻真连着几台、分别连着谁」，
// 终端网格、SFTP 与传输队列一概不过去。都在 UI 线程上调用。

// ConnectedTargets 报告当前真正连着的 SSH 资产名，一页会话一条。
// 用名字而不是 ID 和工作台的资产卡对齐：EngineConfig 里只有 Name
// （见 Engine.Config），会话页没有另存 Profile ID。
func (w *Workspace) ConnectedTargets() []string {
	var out []string
	for _, t := range w.tabs {
		if name := t.view.connectedTarget(); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// connectedTarget 返回这一页连着的资产名；没连上就是空串。
// 只连「已连接」不算连接中——连接中的会话随时可能失败，工作台不该先替它占位。
func (v *View) connectedTarget() string {
	if v.phase != phaseConnected {
		return ""
	}
	v.engineMu.RLock()
	defer v.engineMu.RUnlock()
	if v.engine == nil {
		return ""
	}
	return v.engine.Config().Name
}
