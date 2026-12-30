package audit

import (
	"errors"

	"github.com/xlsft/zinc/internal/driver"
)

type Capture struct {
	Full, Freeze     bool
	Selector, Format string
}

func (s Capture) Screenshot(p *Page) ([]byte, error) {
	if s.Freeze {
		if err := p.Eval(`(async()=>{for(const a of document.getAnimations()) a.pause();await document.fonts.ready;return true})()`, nil); err != nil {
			return nil, err
		}
	}
	var clip *driver.Rect
	if s.Selector != "" || s.Full {
		var rect driver.Rect
		err := p.Eval(`(()=>{const q=`+JSString(s.Selector)+`;if(!q)return {x:0,y:0,width:document.documentElement.scrollWidth,height:document.documentElement.scrollHeight};const el=document.querySelector(q); if(!el)return {};const r=el.getBoundingClientRect();return {x:r.x+scrollX,y:r.y+scrollY,width:r.width,height:r.height}})()`, &rect)
		if err != nil {
			return nil, err
		}
		if !ValidSize(int(rect.Width), int(rect.Height)) {
			return nil, errors.New("empty or oversized capture area, check the selector or page dimensions")
		}
		if s.Selector != "" || !p.Firefox {
			clip = &rect
		}
	}
	return p.Screenshot(s.Format, s.Full, clip)
}
