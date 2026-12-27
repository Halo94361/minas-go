package views

// clampViewerPan 把查看器平移量限制在缩放后画面不脱离可视区的边界内。
// 缩放后的画面宽高小于可视区时，对应方向的平移量夹紧为 0，使缩小后自动回到中心。
func clampViewerPan(zoom, panX, panY, fitW, fitH, availW, availH float32) (float32, float32) {
	limitX := max(0, (fitW*zoom-availW)/2)
	limitY := max(0, (fitH*zoom-availH)/2)
	return clampFloat(panX, -limitX, limitX), clampFloat(panY, -limitY, limitY)
}

// panAroundZoomPoint 计算围绕某点缩放后的平移量，使光标下的图像点在缩放前后保持不动。
// cx、cy 为缩放参考点相对查看区中心的屏幕坐标（DIP）。
func panAroundZoomPoint(panX, panY, cx, cy, oldZoom, newZoom float32) (float32, float32) {
	if oldZoom <= 0 {
		return panX, panY
	}
	k := newZoom / oldZoom
	nx := cx - (cx-panX)*k
	ny := cy - (cy-panY)*k
	return nx, ny
}

func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
